package postgres

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/pemistahl/lingua-go"

	"github.com/getfider/fider/app/models/entity"
	"github.com/getfider/fider/app/models/enum"
	"github.com/getfider/fider/app/models/query"
	"github.com/gosimple/slug"
	"github.com/lib/pq"

	"github.com/getfider/fider/app/pkg/bus"
	"github.com/getfider/fider/app/pkg/env"

	"github.com/getfider/fider/app/models/cmd"
	"github.com/getfider/fider/app/pkg/dbx"
	"github.com/getfider/fider/app/pkg/errors"
	"github.com/getfider/fider/app/services/sqlstore/dbEntities"
)

var (
	sqlSelectPostsWhere = `	WITH
													agg_tags AS (
														SELECT
																post_id,
																ARRAY_REMOVE(ARRAY_AGG(tags.slug), NULL) as tags
														FROM post_tags
														INNER JOIN tags
														ON tags.ID = post_tags.TAG_ID
														AND tags.tenant_id = post_tags.tenant_id
														WHERE post_tags.tenant_id = $1
														%s
														GROUP BY post_id
													),
													agg_comments AS (
															SELECT
																	post_id,
																	COUNT(CASE WHEN comments.created_at > CURRENT_DATE - INTERVAL '30 days' AND comments.is_approved = true THEN 1 END) as recent,
																	COUNT(CASE WHEN comments.is_approved = true THEN 1 END) as all
															FROM comments
															INNER JOIN posts
															ON posts.id = comments.post_id
															AND posts.tenant_id = comments.tenant_id
															WHERE posts.tenant_id = $1
															AND comments.deleted_at IS NULL
															GROUP BY post_id
													),
													agg_votes AS (
															SELECT
															post_id,
																	COUNT(CASE WHEN post_votes.created_at > CURRENT_DATE - INTERVAL '30 days'  THEN 1 END) as recent,
																	COUNT(*) as all
															FROM post_votes
															INNER JOIN posts
															ON posts.id = post_votes.post_id
															AND posts.tenant_id = post_votes.tenant_id
															WHERE posts.tenant_id = $1
															GROUP BY post_id
													)
													SELECT p.id,
																p.number,
																p.title,
																p.slug,
																p.description,
																p.created_at,
																p.search,
																p.language,
																COALESCE(agg_s.all, 0) as votes_count,
																COALESCE(agg_c.all, 0) as comments_count,
																COALESCE(agg_s.recent, 0) AS recent_votes_count,
																COALESCE(agg_c.recent, 0) AS recent_comments_count,
																p.status,
																u.id AS user_id,
																u.name AS user_name,
																u.email AS user_email,
																u.role AS user_role,
																u.status AS user_status,
																u.avatar_type AS user_avatar_type,
																u.avatar_bkey AS user_avatar_bkey,
																p.response,
																p.response_date,
																r.id AS response_user_id,
																r.name AS response_user_name,
																r.email AS response_user_email,
																r.role AS response_user_role,
																r.status AS response_user_status,
																r.avatar_type AS response_user_avatar_type,
																r.avatar_bkey AS response_user_avatar_bkey,
																d.number AS original_number,
																d.title AS original_title,
																d.slug AS original_slug,
																d.status AS original_status,
																COALESCE(agg_t.tags, ARRAY[]::text[]) AS tags,
																COALESCE(%s, false) AS has_voted,
																p.is_approved
													FROM posts p
													INNER JOIN users u
													ON u.id = p.user_id
													AND u.tenant_id = $1
													LEFT JOIN users r
													ON r.id = p.response_user_id
													AND r.tenant_id = $1
													LEFT JOIN posts d
													ON d.id = p.original_id
													AND d.tenant_id = $1
													LEFT JOIN agg_comments agg_c
													ON agg_c.post_id = p.id
													LEFT JOIN agg_votes agg_s
													ON agg_s.post_id = p.id
													LEFT JOIN agg_tags agg_t
													ON agg_t.post_id = p.id
													WHERE p.status != ` + strconv.Itoa(int(enum.PostDeleted)) + ` AND %s`
)

func postIsReferenced(ctx context.Context, q *query.PostIsReferenced) error {
	return using(ctx, func(trx *dbx.Trx, tenant *entity.Tenant, user *entity.User) error {
		q.Result = false

		exists, err := trx.Exists(`
			SELECT 1 FROM posts p
			INNER JOIN posts o
			ON o.tenant_id = p.tenant_id
			AND o.id = p.original_id
			WHERE p.tenant_id = $1
			AND o.id = $2`, tenant.ID, q.PostID)
		if err != nil {
			return errors.Wrap(err, "failed to check if post is referenced")
		}

		q.Result = exists
		return nil
	})
}

func setPostResponse(ctx context.Context, c *cmd.SetPostResponse) error {
	return using(ctx, func(trx *dbx.Trx, tenant *entity.Tenant, user *entity.User) error {
		if c.Status == enum.PostDuplicate {
			return errors.New("Use MarkAsDuplicate to change an post status to Duplicate")
		}

		respondedAt := time.Now()
		if c.Post.Status == c.Status && c.Post.Response != nil {
			respondedAt = c.Post.Response.RespondedAt
		}

		_, err := trx.Execute(`
		UPDATE posts
		SET response = $3, original_id = NULL, response_date = $4, response_user_id = $5, status = $6
		WHERE id = $1 and tenant_id = $2
		`, c.Post.ID, tenant.ID, c.Text, respondedAt, user.ID, c.Status)
		if err != nil {
			return errors.Wrap(err, "failed to update post's response")
		}

		if c.Status == enum.PostDeleted {
			_, err = trx.Execute("DELETE FROM notifications WHERE tenant_id = $1 AND post_id = $2", tenant.ID, c.Post.ID)
			if err != nil {
				return errors.Wrap(err, "failed to delete notifications of deleted post")
			}
		}

		c.Post.Status = c.Status
		c.Post.Response = &entity.PostResponse{
			Text:        c.Text,
			RespondedAt: respondedAt,
			User:        user,
		}
		return nil
	})
}

func markPostAsDuplicate(ctx context.Context, c *cmd.MarkPostAsDuplicate) error {
	return using(ctx, func(trx *dbx.Trx, tenant *entity.Tenant, user *entity.User) error {
		respondedAt := time.Now()
		if c.Post.Status == enum.PostDuplicate && c.Post.Response != nil {
			respondedAt = c.Post.Response.RespondedAt
		}

		var users []*dbEntities.User
		err := trx.Select(&users, "SELECT user_id AS id FROM post_votes WHERE post_id = $1 AND tenant_id = $2", c.Post.ID, tenant.ID)
		if err != nil {
			return errors.Wrap(err, "failed to get votes of post with id '%d'", c.Post.ID)
		}

		for _, u := range users {
			err := bus.Dispatch(ctx, &cmd.AddVote{Post: c.Original, User: u.ToModel(ctx)})
			if err != nil {
				return err
			}
		}

		_, err = trx.Execute(`
		UPDATE posts
		SET response = '', original_id = $3, response_date = $4, response_user_id = $5, status = $6
		WHERE id = $1 and tenant_id = $2
		`, c.Post.ID, tenant.ID, c.Original.ID, respondedAt, user.ID, enum.PostDuplicate)
		if err != nil {
			return errors.Wrap(err, "failed to update post's response")
		}

		c.Post.Status = enum.PostDuplicate
		c.Post.Response = &entity.PostResponse{
			RespondedAt: respondedAt,
			User:        user,
			Original: &entity.OriginalPost{
				Number: c.Original.Number,
				Title:  c.Original.Title,
				Slug:   c.Original.Slug,
				Status: c.Original.Status,
			},
		}
		return nil
	})
}

func countPostPerStatus(ctx context.Context, q *query.CountPostPerStatus) error {
	return using(ctx, func(trx *dbx.Trx, tenant *entity.Tenant, user *entity.User) error {

		type dbStatusCount struct {
			Status enum.PostStatus `db:"status"`
			Count  int             `db:"count"`
		}

		q.Result = make(map[enum.PostStatus]int)
		stats := []*dbStatusCount{}
		err := trx.Select(&stats, "SELECT status, COUNT(*) AS count FROM posts WHERE tenant_id = $1 GROUP BY status", tenant.ID)
		if err != nil {
			return errors.Wrap(err, "failed to count posts per status")
		}

		for _, v := range stats {
			q.Result[v.Status] = v.Count
		}
		return nil
	})
}

func addNewPost(ctx context.Context, c *cmd.AddNewPost) error {
	return using(ctx, func(trx *dbx.Trx, tenant *entity.Tenant, user *entity.User) error {
		isApproved := !tenant.IsModerationEnabled || !user.RequiresModeration()
		var id int
		// Detect language using lingua-go
		lang := detectPostLanguage(c.Title, c.Description)

		err := trx.Get(&id,
			`INSERT INTO posts (title, slug, number, description, tenant_id, user_id, created_at, status, is_approved, language, approved_at)
			 VALUES ($1, $2, (SELECT COALESCE(MAX(number), 0) + 1 FROM posts p WHERE p.tenant_id = $4), $3, $4, $5, $6, 0, $7, $8, CASE WHEN $7 THEN NOW() END)
			 RETURNING id`, c.Title, slug.Make(c.Title), c.Description, tenant.ID, user.ID, time.Now(), isApproved, lang)
		if err != nil {
			return errors.Wrap(err, "failed add new post")
		}

		q := &query.GetPostByID{PostID: id}
		if err := getPostByID(ctx, q); err != nil {
			return err
		}
		c.Result = q.Result

		if err := internalAddSubscriber(trx, q.Result, tenant, user, false); err != nil {
			return err
		}

		return nil
	})
}

func updatePost(ctx context.Context, c *cmd.UpdatePost) error {
	return using(ctx, func(trx *dbx.Trx, tenant *entity.Tenant, user *entity.User) error {
		// Detect language using lingua-go
		lang := detectPostLanguage(c.Title, c.Description)
		// An edit by a user who requires moderation goes back to the moderation queue
		keepApproval := !tenant.IsModerationEnabled || !user.RequiresModeration()
		_, err := trx.Execute(`UPDATE posts SET title = $1, slug = $2, description = $3, language = $4, is_approved = is_approved AND $7
								 WHERE id = $5 AND tenant_id = $6`, c.Title, slug.Make(c.Title), c.Description, lang, c.Post.ID, tenant.ID, keepApproval)

		if err != nil {
			return errors.Wrap(err, "failed update post")
		}

		q := &query.GetPostByID{PostID: c.Post.ID}
		if err := getPostByID(ctx, q); err != nil {
			return err
		}
		c.Result = q.Result
		return nil
	})
}

// detectPostLanguage uses lingua-go to detect the language of a post and maps it to a PostgreSQL tsvector config or 'simple'.
// All language mappings are centralized in app/models/enum/locale.go
func detectPostLanguage(title, description string) string {
	// Get all supported lingua languages from the centralized locale enum
	linguaLangs := enum.GetLinguaLanguages()
	detector := lingua.NewLanguageDetectorBuilder().FromLanguages(linguaLangs...).Build()
	text := strings.TrimSpace(title + " " + description)
	lang, exists := detector.DetectLanguageOf(text)
	if !exists {
		return "simple"
	}

	locale, ok := enum.GetLocaleByLinguaLanguage(lang)
	if !ok {
		return "simple"
	}

	// Map to PostgreSQL tsvector config using the locale's PostgresConfig
	return locale.PostgresConfig
}

func getPostByID(ctx context.Context, q *query.GetPostByID) error {
	return using(ctx, func(trx *dbx.Trx, tenant *entity.Tenant, user *entity.User) error {
		post, err := querySinglePost(ctx, trx, buildSinglePostQuery(user, "p.tenant_id = $1 AND p.id = $2"), tenant.ID, q.PostID)
		if err != nil {
			return errors.Wrap(err, "failed to get post with id '%d'", q.PostID)
		}
		q.Result = post
		return nil
	})
}

func getPostBySlug(ctx context.Context, q *query.GetPostBySlug) error {
	return using(ctx, func(trx *dbx.Trx, tenant *entity.Tenant, user *entity.User) error {
		post, err := querySinglePost(ctx, trx, buildSinglePostQuery(user, "p.tenant_id = $1 AND p.slug = $2"), tenant.ID, q.Slug)
		if err != nil {
			return errors.Wrap(err, "failed to get post with slug '%s'", q.Slug)
		}
		q.Result = post
		return nil
	})
}

func getPostByNumber(ctx context.Context, q *query.GetPostByNumber) error {
	return using(ctx, func(trx *dbx.Trx, tenant *entity.Tenant, user *entity.User) error {
		post, err := querySinglePost(ctx, trx, buildSinglePostQuery(user, "p.tenant_id = $1 AND p.number = $2"), tenant.ID, q.Number)
		if err != nil {
			return errors.Wrap(err, "failed to get post with number '%d'", q.Number)
		}
		q.Result = post
		return nil
	})
}

func preprocessSearchQuery(query string) string {
	// Common noise words that don't add search value

	noiseWords := env.SearchNoiseWords()

	words := strings.Fields(strings.ToLower(query))
	var filteredWords []string

	for _, word := range words {
		isNoise := false
		for _, noise := range noiseWords {
			if word == noise {
				isNoise = true
				break
			}
		}
		if !isNoise && len(word) > 2 { // Also filter very short words
			filteredWords = append(filteredWords, word)
		}
	}

	return strings.Join(filteredWords, " ")
}

var searchVisiblePosts = "p.tenant_id = $1 AND p.status = ANY($2) AND p.status != " + strconv.Itoa(int(enum.PostDeleted))

// searchTerm puts quotes around a word, thus the text search reads it as one word.
const searchTerm = `'''' || replace(replace(term, '\', '\\'), '''', '''''') || ''''`

// searchRanking finds and sorts the posts for the search words ($3).
//   - A main word has 3 or more letters (or is CJK) and is not a stop word. A post must have 1 main word.
//     The letters are counted after the accents go away. Thus, 1 letter with many accents is not a main word.
//     Short words and stop words only change the order. When there is no main word, each word must be the full word.
//     When no post has the full word, the word also finds the words that start with it ("k8" finds "k8s").
//     A word with 1 letter does not, because almost each post has a word that starts with it ("c++" becomes "c").
//   - post_words contains each word of the approved posts. A main word also finds the words that contain it ("plan" finds "stundenplan").
//     A number next to a main word also finds a longer number ("11" finds "25.11.06"). Only 300 words for each search word, because more words make the search slow.
//   - A main word gets a typing-error match only when no visible post has the word. Thus, one post with "calender" stops this match for "calender".
//     Only the first 3 of these words get this match, because it reads all words of post_words.
//     2 letters in the wrong order are 2 changes, but they count as 1 ("exprot" finds "export").
//   - tally_keys is a key list, not a join. With a join, Postgres can compare each post with each match, and that is very slow.
//     The search reads it with a subquery. Thus, Postgres reads the key list only one time, not one time for each post.
//   - The sort counts the main words first. Thus, a post with "sie" and "wird" does not come before a post with the important words of a sentence.
//   - The sort has 3 steps. Thus, Postgres does the slow steps (title check, ts_rank_cd) only for the top posts.
//   - When 2 posts are equal, the old post comes first. Thus, a user sees the first post of a topic before its duplicates.
const searchRanking = `
	WITH search_words AS MATERIALIZED (
		SELECT ord::int, word, lower(unaccent(word)) AS plain, (cjk OR length(lower(unaccent(word))) >= 3) AND numnode(to_tsquery($6::regconfig, word)) > 0 AS main
		FROM unnest($3::text[], $4::bool[]) WITH ORDINALITY AS u(word, cjk, ord)
	), words AS MATERIALIZED (
		SELECT *, main OR EXISTS (SELECT FROM search_words s WHERE s.main) AS prefix FROM search_words
	), word_queries AS MATERIALIZED (
		SELECT ord, word || CASE WHEN prefix THEN ':*' ELSE '' END AS query FROM words
	), rank_query AS (
		SELECT string_agg(query, ' | ') AS q FROM word_queries
	), stemmed AS MATERIALIZED (
		SELECT wq.ord, config, to_tsquery(config::regconfig, wq.query) AS q, to_tsquery('simple', wq.query) AS simple_q
		FROM word_queries wq, unnest($5::text[]) AS config
	), infix_terms AS MATERIALIZED (
		SELECT ord, term, as_word FROM (
			SELECT w.ord, v.word AS term, starts_with(v.plain, w.plain) AS as_word,
				row_number() OVER (PARTITION BY w.ord ORDER BY starts_with(v.plain, w.plain) DESC, length(v.word), v.word) AS n
			FROM words w
			JOIN post_words v ON v.tenant_id = $1 AND v.plain LIKE '%%' || w.plain || '%%'
			WHERE (w.main OR (w.prefix AND w.word ~ '^[0-9]+$')) AND NOT starts_with(v.word, w.word)
		) AS t
		WHERE n <= 300
	), direct_arms AS MATERIALIZED (
		SELECT ord, NULL::text[] AS languages, true AS as_word, to_tsquery('simple', query) AS q FROM word_queries
		UNION ALL
		SELECT ord, array_agg(config), true, q FROM stemmed
		WHERE numnode(q) > 0 AND q <> simple_q
		GROUP BY ord, q
		UNION ALL
		SELECT ord, NULL, as_word, string_agg(` + searchTerm + `, ' | ')::tsquery FROM infix_terms
		GROUP BY ord, as_word
	), direct_hits AS MATERIALIZED (
		SELECT a.ord, p.id, 0 AS distance, a.as_word
		FROM direct_arms a CROSS JOIN LATERAL (
			SELECT p.id FROM posts p
			WHERE %[1]s AND p.search @@ a.q AND (a.languages IS NULL OR p.language = ANY(a.languages))
		) AS p
		WHERE numnode(a.q) > 0
	), start_hits AS MATERIALIZED (
		SELECT w.ord, p.id, 0 AS distance, true AS as_word
		FROM words w CROSS JOIN LATERAL (
			SELECT p.id FROM posts p WHERE %[1]s AND p.search @@ to_tsquery('simple', w.word || ':*')
		) AS p
		WHERE NOT w.prefix AND length(w.plain) >= 2 AND NOT EXISTS (SELECT FROM direct_hits h WHERE h.ord = w.ord)
	), unknown_words AS MATERIALIZED (
		SELECT * FROM words w
		WHERE w.main AND length(w.plain) BETWEEN 4 AND 255 AND NOT EXISTS (SELECT FROM direct_hits h WHERE h.ord = w.ord)
		ORDER BY ord
		LIMIT 3
	), typo_terms AS MATERIALIZED (
		SELECT ord, term, distance FROM (
			SELECT w.ord, v.word AS term, d.distance,
				row_number() OVER (PARTITION BY w.ord ORDER BY d.distance, length(v.word), v.word) AS n
			FROM unknown_words w
			JOIN post_words v ON v.tenant_id = $1 AND length(v.plain) BETWEEN length(w.plain) - 2 AND LEAST(length(w.plain) + 2, 255)
			CROSS JOIN LATERAL (SELECT levenshtein_less_equal(v.plain, w.plain, 2) AS edits) AS l
			CROSS JOIN LATERAL (
				SELECT CASE
					WHEN l.edits = 2 AND length(v.plain) = length(w.plain) AND translate(v.plain, w.plain, '') = '' AND translate(w.plain, v.plain, '') = '' THEN 1
					ELSE l.edits
				END AS distance
			) AS d
			WHERE d.distance <= LEAST(length(w.plain) / 4, 2)
		) AS t
		WHERE n <= 30
	), typo_arms AS MATERIALIZED (
		SELECT ord, distance, string_agg(` + searchTerm + `, ' | ')::tsquery AS q FROM typo_terms
		GROUP BY ord, distance
	), typo_hits AS MATERIALIZED (
		SELECT a.ord, p.id, a.distance, false AS as_word
		FROM typo_arms a CROSS JOIN LATERAL (
			SELECT p.id FROM posts p WHERE %[1]s AND p.search @@ a.q
		) AS p
	), tally AS MATERIALIZED (
		SELECT id, COUNT(*) FILTER (WHERE words.main) AS found_main, COUNT(*) AS found, SUM(distance) AS distance, COUNT(*) FILTER (WHERE as_word) AS found_as_word
		FROM (
			SELECT id, ord, MIN(distance) AS distance, bool_or(as_word) AS as_word
			FROM (SELECT * FROM direct_hits UNION ALL SELECT * FROM start_hits UNION ALL SELECT * FROM typo_hits) AS hits
			GROUP BY id, ord
		) AS per_word
		JOIN words USING (ord)
		GROUP BY id
		HAVING bool_or(words.main) OR NOT EXISTS (SELECT FROM words WHERE main)
	), tally_keys AS MATERIALIZED (
		SELECT jsonb_object_agg(id, jsonb_build_array(found, distance, found_as_word, found_main)) AS keys FROM tally
	)
	SELECT (ranked.post).* FROM (
		SELECT top.*, (SELECT COUNT(*) FROM words w WHERE strpos(lower(unaccent((top.post).title)), w.plain) > 0) AS found_in_title
		FROM (
			SELECT q AS post, (t.key->>0)::int AS found, (t.key->>1)::int AS distance, (t.key->>2)::int AS found_as_word, (t.key->>3)::int AS found_main
			FROM (%[2]s) AS q, LATERAL (SELECT (SELECT keys FROM tally_keys)->q.id::text AS key) AS t
			WHERE 1 = 1 %[3]s
			ORDER BY found_main DESC, found DESC, distance, found_as_word DESC
		) AS top
		ORDER BY top.found_main DESC, top.found DESC, top.distance, top.found_as_word DESC, found_in_title DESC
	) AS ranked, rank_query
	ORDER BY ranked.found_main DESC, ranked.found DESC, ranked.distance, ranked.found_as_word DESC, ranked.found_in_title DESC,
		ts_rank_cd((ranked.post).search, to_tsquery(map_language_to_tsvector((ranked.post).language), rank_query.q)) +
		ts_rank_cd((ranked.post).search, to_tsquery('simple', rank_query.q)) DESC, (ranked.post).id
	LIMIT %[4]s`

// Postgres sends a notice for each post when a search word is a stop word. This stops these notices.
const searchQuiet = "SET LOCAL client_min_messages = warning"

// The search has many small steps. For a large tenant, Postgres can compile them first, and that makes each search almost 1 second slower.
const searchNoCompile = "SET LOCAL jit = off"

func searchConfigs() []string {
	seen := map[string]bool{"simple": true}
	configs := []string{}
	for _, locale := range enum.AllLocales {
		if !seen[locale.PostgresConfig] {
			seen[locale.PostgresConfig] = true
			configs = append(configs, locale.PostgresConfig)
		}
	}
	return configs
}

func tenantSearchConfig(tenant *entity.Tenant) string {
	if locale, found := enum.GetLocaleByCode(tenant.Locale); found {
		return locale.PostgresConfig
	}
	return "simple"
}

// A search with many common words can be slow, and all visitors can start it. Thus, Postgres stops a search that is too slow.
// The time limit goes away after the search, or it also stops the next statements of the same request.
const searchTimeout = "SET LOCAL statement_timeout = %d"
const searchNoTimeout = "SET LOCAL statement_timeout = DEFAULT"

func selectPostsByWords(ctx context.Context, trx *dbx.Trx, posts *[]*dbEntities.Post, tenant *entity.Tenant, user *entity.User, statuses []enum.PostStatus, tsQuery, moderationFilter, condition, limit string, extraParams ...any) error {
	if _, err := trx.Execute(searchQuiet); err != nil {
		return err
	}
	if _, err := trx.Execute(searchNoCompile); err != nil {
		return err
	}
	if _, err := trx.Execute(fmt.Sprintf(searchTimeout, env.Config.SearchTimeout.Milliseconds())); err != nil {
		return err
	}

	words, cjk := searchWords(tsQuery)
	params := append([]any{
		tenant.ID,
		pq.Array(statuses),
		pq.Array(words),
		pq.Array(cjk),
		pq.Array(searchConfigs()),
		tenantSearchConfig(tenant),
	}, extraParams...)

	innerQuery := buildPostQuery(user, "p.tenant_id = $1 AND p.status = ANY($2) AND p.id IN (SELECT id FROM tally)", moderationFilter)
	visible := searchVisiblePosts + postApprovalFilter(user, moderationFilter)
	sql := fmt.Sprintf(searchRanking, visible, innerQuery, condition, limit)
	if err := trx.Select(posts, sql, params...); err != nil {
		// Postgres gives the same error for the time limit and for a request that the client stopped. Only the time limit must be an error.
		if errors.Cause(err) == context.Canceled && ctx.Err() == nil {
			return errors.New("search stopped after %s (SEARCH_TIMEOUT)", env.Config.SearchTimeout)
		}
		return err
	}

	_, err := trx.Execute(searchNoTimeout)
	return err
}

func findSimilarPosts(ctx context.Context, q *query.FindSimilarPosts) error {
	return using(ctx, func(trx *dbx.Trx, tenant *entity.Tenant, user *entity.User) error {
		filteredQuery := preprocessSearchQuery(q.Query)
		tsQuery := ToTSQuery(SanitizeString(q.Query))

		var (
			posts []*dbEntities.Post
			err   error
		)

		if filteredQuery == "" || tsQuery == "" {
			q.Result = make([]*entity.Post, 0)
		} else {
			err = selectPostsByWords(ctx, trx, &posts, tenant, user, []enum.PostStatus{
				enum.PostOpen,
				enum.PostStarted,
				enum.PostPlanned,
				enum.PostCompleted,
				enum.PostDeclined,
			}, tsQuery, "", "", "5")
		}
		if err != nil {
			return errors.Wrap(err, "failed to find similar posts")
		}

		q.Result = make([]*entity.Post, len(posts))
		for i, post := range posts {
			q.Result[i] = post.ToModel(ctx)
		}
		return nil
	})
}

func searchPosts(ctx context.Context, q *query.SearchPosts) error {
	return using(ctx, func(trx *dbx.Trx, tenant *entity.Tenant, user *entity.User) error {
		innerQuery := buildPostQuery(user, "p.tenant_id = $1 AND p.status = ANY($2)", q.ModerationFilter)

		if q.Tags == nil {
			q.Tags = []string{}
		}

		if q.Statuses == nil {
			q.Statuses = []enum.PostStatus{}
		}

		if q.Limit != "all" {
			if _, err := strconv.Atoi(q.Limit); err != nil {
				q.Limit = "30"
			}
		}

		var (
			posts []*dbEntities.Post
			err   error
		)
		if q.Query != "" {
			tsQuery := ToTSQuery(SanitizeString(q.Query))
			if tsQuery == "" {
				q.Result = make([]*entity.Post, 0)
				return nil
			}

			condition, statuses, _ := getViewData(*q, 7)

			if q.MyPostsOnly && user != nil {
				condition += " AND user_id = " + strconv.Itoa(user.ID)
			}

			var tags []any
			if len(q.Tags) > 0 && !q.NoTagsOnly {
				tags = append(tags, pq.Array(q.Tags))
			}
			err = selectPostsByWords(ctx, trx, &posts, tenant, user, statuses, tsQuery, q.ModerationFilter, condition, q.Limit, tags...)
		} else {
			condition, statuses, sort := getViewData(*q, 3)

			if q.MyPostsOnly && user != nil {
				condition += " AND user_id = " + strconv.Itoa(user.ID)
			}

			sql := fmt.Sprintf(`
				SELECT * FROM (%s) AS q
				WHERE 1 = 1 %s
				ORDER BY %s DESC
				LIMIT %s
			`, innerQuery, condition, sort, q.Limit)
			params := []interface{}{tenant.ID, pq.Array(statuses)}
			if len(q.Tags) > 0 && !q.NoTagsOnly {
				params = append(params, pq.Array(q.Tags))
			}
			err = trx.Select(&posts, sql, params...)
		}

		if err != nil {
			return errors.Wrap(err, "failed to search posts")
		}

		q.Result = make([]*entity.Post, len(posts))
		for i, post := range posts {
			q.Result[i] = post.ToModel(ctx)
		}
		return nil
	})
}

func getAllPosts(ctx context.Context, q *query.GetAllPosts) error {
	return using(ctx, func(trx *dbx.Trx, tenant *entity.Tenant, user *entity.User) error {
		searchQuery := &query.SearchPosts{View: "all", Limit: "all"}
		if err := searchPosts(ctx, searchQuery); err != nil {
			return errors.Wrap(err, "failed to get all posts")
		}
		q.Result = searchQuery.Result
		return nil
	})
}

func querySinglePost(ctx context.Context, trx *dbx.Trx, query string, args ...any) (*entity.Post, error) {
	post := dbEntities.Post{}

	if err := trx.Get(&post, query, args...); err != nil {
		return nil, err
	}

	return post.ToModel(ctx), nil
}

func buildPostQuery(user *entity.User, filter string, moderationFilter string) string {
	tagCondition := `AND tags.is_public = true`
	if user != nil && user.IsCollaborator() {
		tagCondition = ``
	}
	hasVotedSubQuery := "null"
	if user != nil {
		hasVotedSubQuery = fmt.Sprintf("(SELECT true FROM post_votes WHERE post_id = p.id AND user_id = %d)", user.ID)
	}

	combinedFilter := filter + postApprovalFilter(user, moderationFilter)
	return fmt.Sprintf(sqlSelectPostsWhere, tagCondition, hasVotedSubQuery, combinedFilter)
}

func postApprovalFilter(user *entity.User, moderationFilter string) string {
	// Add approval filtering based on moderation filter and user permissions
	approvalFilter := ""

	// If user is a collaborator and has specified a moderation filter, apply it
	if user != nil && user.IsCollaborator() && moderationFilter != "" {
		switch moderationFilter {
		case "pending":
			// Show only unapproved posts
			approvalFilter = " AND p.is_approved = false"
		case "approved":
			// Show only approved posts
			approvalFilter = " AND p.is_approved = true"
		}
		// If moderationFilter is neither "pending" nor "approved", show all posts (no filter)
	} else if user != nil {
		// Regular authenticated users can see approved posts + their own unapproved posts
		approvalFilter = fmt.Sprintf(" AND (p.is_approved = true OR p.user_id = %d)", user.ID)
	} else {
		// Anonymous users can only see approved posts
		approvalFilter = " AND p.is_approved = true"
	}

	return approvalFilter
}

// buildSinglePostQuery is used for fetching individual posts (by ID, slug, or number)
// Collaborators can view any post for moderation purposes
func buildSinglePostQuery(user *entity.User, filter string) string {
	tagCondition := `AND tags.is_public = true`
	if user != nil && user.IsCollaborator() {
		tagCondition = ``
	}
	hasVotedSubQuery := "null"
	if user != nil {
		hasVotedSubQuery = fmt.Sprintf("(SELECT true FROM post_votes WHERE post_id = p.id AND user_id = %d)", user.ID)
	}

	// Approval filtering for single post views
	approvalFilter := ""
	if user != nil && user.IsCollaborator() {
		// Collaborators can view any post (for moderation purposes)
		approvalFilter = ""
	} else if user != nil {
		// Regular authenticated users can see approved posts + their own unapproved posts
		approvalFilter = fmt.Sprintf(" AND (p.is_approved = true OR p.user_id = %d)", user.ID)
	} else {
		// Anonymous users can only see approved posts
		approvalFilter = " AND p.is_approved = true"
	}

	combinedFilter := filter + approvalFilter
	return fmt.Sprintf(sqlSelectPostsWhere, tagCondition, hasVotedSubQuery, combinedFilter)
}
