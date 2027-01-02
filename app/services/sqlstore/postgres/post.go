package postgres

import (
	"context"
	"fmt"
	"slices"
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
														%[1]s
														%[4]s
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
															%[4]s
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
															%[4]s
															GROUP BY post_id
													)
													SELECT p.id,
																p.number,
																p.title,
																p.slug,
																p.description,
																p.created_at,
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
																COALESCE(%[2]s, false) AS has_voted,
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
													WHERE p.status != ` + strconv.Itoa(int(enum.PostDeleted)) + ` AND %[3]s`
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
			Total  int             `db:"total"`
			Count  int             `db:"count"`
		}

		q.Result = make(map[enum.PostStatus]int)
		q.Total = 0
		stats := []*dbStatusCount{}
		err := trx.Select(&stats, fmt.Sprintf(`
			SELECT p.status, COUNT(*) AS total, COUNT(*) FILTER (WHERE %s) AS count
			FROM posts p
			WHERE p.tenant_id = $1 AND p.status != $2
			GROUP BY p.status`, approvedOrOwnPosts(user)), tenant.ID, enum.PostDeleted)
		if err != nil {
			return errors.Wrap(err, "failed to count posts per status")
		}

		isStaff := user != nil && user.IsCollaborator()
		for _, v := range stats {
			if isStaff {
				q.Total += v.Total
			} else {
				q.Total += v.Count
			}
			if v.Count > 0 {
				q.Result[v.Status] = v.Count
			}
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

// withoutNoiseWords keeps the words with 1 or 2 letters. They only change the order, and without "to" the word "To-Do" is broken.
// When all words are noise words, it returns no words.
func withoutNoiseWords(words []string, noiseWordList string) []string {
	noiseWords := splitWords(noiseWordList)
	isNoise := func(word string) bool { return slices.Contains(noiseWords, word) }
	if !slices.ContainsFunc(words, func(word string) bool { return !isNoise(word) }) {
		return nil
	}
	return slices.DeleteFunc(words, func(word string) bool { return len(word) > 2 && isNoise(word) })
}

var searchVisiblePosts = "p.tenant_id = $1 AND p.status = ANY($2) AND p.status != " + strconv.Itoa(int(enum.PostDeleted))

// searchTerm puts quotes around a word, thus the text search reads it as one word.
const searchTerm = `'''' || replace(replace(term, '\', '\\'), '''', '''''') || ''''`

// The search has 5 steps: searchWords, searchMatches, searchTypos, searchScore and searchOrder.
// Each match has a quality: 1 is the word as typed, and a lower number is a weaker match.
// The result is only the post IDs in the correct sequence. A second statement gets the votes, comments and tags,
// because Postgres expects 1 match, and a join for thousands of matches is then very slow.
const searchRanking = "WITH " + searchWords + ", " + searchMatches + ", " + searchTypos + ", " + searchScore + searchOrder

// Step 1: which words are important?
//   - A main word has 3 or more letters (or is CJK) and is not a stop word. A post must have 1 main word. Other words only change the order.
//   - The letters are counted after the accents go away. Thus, 1 letter with many accents is not a main word.
const searchWords = `words AS MATERIALIZED (
		SELECT ord, word, cjk, plain, main, has_main, word || CASE WHEN has_main THEN ':*' ELSE '' END AS query,
			CASE WHEN main OR NOT has_main THEN 1000 WHEN stop_word THEN 0 ELSE 300 END AS weight
		FROM (
			SELECT ord, word, cjk, plain, stop_word, main, bool_or(main) OVER () AS has_main
			FROM unnest($3::text[], $4::bool[]) WITH ORDINALITY AS u(word, cjk, ord)
			CROSS JOIN LATERAL (SELECT search_plain(word) AS plain) AS p
			CROSS JOIN LATERAL (SELECT numnode(to_tsquery($6::regconfig, word)) = 0 AS stop_word) AS s
			CROSS JOIN LATERAL (SELECT (cjk OR length(plain) >= 3) AND NOT stop_word AS main) AS m
		) AS w
	)`

// Step 2: which posts have the words?
//   - infix_terms: a main word also finds the words that contain it ("plan" finds "stundenplan"). More than 300 words make the search slow.
//     The index for word parts needs 3 letters. Without it, Postgres reads the words of all tenants. Thus, short words read only the words of the tenant.
//   - direct_arms: the word as typed, its word forms in the language of the post, its word forms in the language of the tenant
//     (because the language of a post can be wrong), and the words from infix_terms.
//   - CJK has no spaces between words, thus a word can be a full sentence, and 300 words are only 300 posts. Thus, a CJK word is also searched in the full text.
//     infix_terms is still necessary for CJK, because it finds the other Japanese letters ("カギ" finds "かぎ").
//   - start_hits: when there is no main word, a short word also finds the words that start with it ("k8" finds "k8s").
//     A word with 1 letter does not, because almost each post has a word that starts with it ("c++" becomes "c").
const searchMatches = `infix_terms AS MATERIALIZED (
		SELECT ord, term, CASE WHEN at_start THEN 1 ELSE 0.8 END AS quality FROM (
			SELECT w.ord, v.word AS term, at_start, row_number() OVER (PARTITION BY w.ord ORDER BY at_start DESC, length(v.word), v.word) AS n
			FROM words w
			CROSS JOIN LATERAL (
				SELECT * FROM post_words WHERE tenant_id = $1 AND length(w.plain) >= 3 AND plain LIKE '%%' || w.plain || '%%'
				UNION ALL
				SELECT * FROM post_words WHERE tenant_id = $1 AND length(w.plain) < 3 AND strpos(plain, w.plain) > 0
			) AS v
			CROSS JOIN LATERAL (SELECT starts_with(v.plain, w.plain) AS at_start) AS s
			WHERE w.main AND NOT starts_with(v.word, w.word)
		) AS t
		WHERE n <= 300
	), direct_arms AS MATERIALIZED (
		SELECT ord, NULL::text[] AS languages, 1 AS quality, to_tsquery('simple', query) AS q FROM words
		UNION ALL
		SELECT ord, array_agg(config), 1, q
		FROM words, unnest($5::text[]) AS config, LATERAL (SELECT to_tsquery(config::regconfig, query) AS q) AS stem
		WHERE q <> to_tsquery('simple', query)
		GROUP BY ord, q
		UNION ALL
		SELECT ord, NULL, 0.8, to_tsquery($6::regconfig, query) FROM words
		WHERE to_tsquery($6::regconfig, query) <> to_tsquery('simple', query)
		UNION ALL
		SELECT ord, NULL, quality, string_agg(` + searchTerm + `, ' | ')::tsquery FROM infix_terms
		GROUP BY ord, quality
	), direct_hits AS MATERIALIZED (
		SELECT a.ord, p.id, a.quality
		FROM direct_arms a CROSS JOIN LATERAL (
			SELECT p.id FROM posts p
			WHERE %[1]s AND p.search @@ a.q AND (a.languages IS NULL OR p.language = ANY(a.languages))
		) AS p
		WHERE numnode(a.q) > 0
		UNION ALL
		SELECT w.ord, p.id, 0.8
		FROM words w CROSS JOIN LATERAL (
			SELECT p.id FROM posts p WHERE %[1]s AND (p.title ILIKE '%%' || w.word || '%%' OR p.description ILIKE '%%' || w.word || '%%')
		) AS p
		WHERE w.cjk
	), start_hits AS MATERIALIZED (
		SELECT w.ord, p.id, CASE WHEN EXISTS (SELECT FROM direct_hits h WHERE h.ord = w.ord) THEN 0.5 ELSE 1 END AS quality
		FROM words w CROSS JOIN LATERAL (
			SELECT p.id FROM posts p WHERE %[1]s AND p.search @@ to_tsquery('simple', w.word || ':*')
		) AS p
		WHERE NOT w.has_main AND length(w.plain) >= 2
	)`

// Step 3: does a word have a typing error?
//   - Only a main word that is in no visible post. Thus, one post with "calender" stops this step for "calender".
//   - Only the first 3 of these words, because this step reads all words of the tenant.
//   - 2 letters in the wrong order are 2 changes, but they count as 1 ("exprot" finds "export").
//   - A CJK word can be a full sentence. It finds the words that have half of its letter pairs.
const searchTypos = `unknown_words AS MATERIALIZED (
		SELECT * FROM words w
		WHERE w.main AND length(w.plain) BETWEEN CASE WHEN w.cjk THEN 3 ELSE 4 END AND 255 AND NOT EXISTS (SELECT FROM direct_hits h WHERE h.ord = w.ord)
		ORDER BY ord
		LIMIT 3
	), typo_terms AS MATERIALIZED (
		SELECT ord, term, plain, quality FROM (
			SELECT w.ord, v.word AS term, v.plain, 0.8 / (1 + d.distance) AS quality,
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
			UNION ALL
			SELECT w.ord, v.word, v.plain, 0.2, row_number() OVER (PARTITION BY w.ord ORDER BY pairs.found DESC, length(v.word), v.word)
			FROM unknown_words w
			JOIN post_words v ON v.tenant_id = $1
			CROSS JOIN LATERAL (
				SELECT COUNT(*) AS found FROM generate_series(1, LEAST(length(w.plain) - 1, 30)) AS i WHERE strpos(v.plain, substr(w.plain, i, 2)) > 0
			) AS pairs
			WHERE w.cjk AND pairs.found * 2 >= LEAST(length(w.plain) - 1, 30)
		) AS t
		WHERE n <= 30
	), typo_hits AS MATERIALIZED (
		SELECT a.ord, p.id, a.quality
		FROM (
			SELECT ord, quality, string_agg(` + searchTerm + `, ' | ')::tsquery AS q FROM typo_terms
			GROUP BY ord, quality
		) AS a CROSS JOIN LATERAL (
			SELECT p.id FROM posts p WHERE %[1]s AND p.search @@ a.q
		) AS p
	)`

// Step 4: how many points does each post get?
//   - Each word gives points. A word in few posts gives more points than a word in many posts. Thus, "support for resend" shows the posts with "resend" first.
const searchScore = `word_hits AS MATERIALIZED (
		SELECT id, ord, MAX(quality) AS quality
		FROM (SELECT * FROM direct_hits UNION ALL SELECT * FROM start_hits UNION ALL SELECT * FROM typo_hits) AS hits
		GROUP BY id, ord
	), tally AS MATERIALIZED (
		SELECT id, SUM(round(weight * quality * (1 + 2 / ln(2 + posts))))::int AS score, COUNT(*) AS found
		FROM word_hits
		JOIN words USING (ord)
		JOIN (SELECT ord, COUNT(*) AS posts FROM word_hits GROUP BY ord) AS usage USING (ord)
		GROUP BY id
		HAVING bool_or(main) OR NOT bool_or(has_main)
	)`

// Step 5: which post comes first?
//   - main_score: the points. When the search text has a special character ("c#", "v2.0.1"), the posts with the text as typed ($7) come first.
//     Without this, "c#" and "c++" are the same search.
//   - title_score: for equal points, a post with the same title comes first, then the posts with more of the words in the title.
//   - Then the text rank. At the end, the old post comes first. Thus, a user sees the first post of a topic before its duplicates.
//   - The sorts are inside each other. Thus, Postgres does the slow checks (title, text rank) only for the top posts.
const searchOrder = `, title_words AS MATERIALIZED (
		SELECT ord, plain FROM words
		UNION ALL
		SELECT ord, plain FROM typo_terms
	)
	SELECT ARRAY(SELECT id FROM (
		SELECT id, main_score, found +
			(SELECT CASE WHEN rtrim(plain, ' .,;:!?') = (SELECT search_plain($7)) THEN 1000 ELSE 0 END + (SELECT COUNT(DISTINCT ord) FROM title_words w WHERE strpos(p.plain, w.plain) > 0)
				FROM (SELECT search_plain(title) AS plain FROM posts WHERE id = top.id OFFSET 0) AS p) AS title_score
		FROM (
			SELECT id, found, score + CASE WHEN $8 THEN (
				SELECT CASE WHEN strpos(lower(title), lower($7)) > 0 THEN 200000 WHEN strpos(lower(description), lower($7)) > 0 THEN 100000 ELSE 0 END
				FROM posts WHERE id = t.id
			) ELSE 0 END AS main_score
			FROM tally t WHERE true %[2]s
			ORDER BY main_score DESC
		) AS top
		ORDER BY main_score DESC, title_score DESC
	) AS ranked
	ORDER BY main_score DESC, title_score DESC,
		(SELECT ts_rank_cd(p.search, to_tsquery(map_language_to_tsvector(p.language), q)) + ts_rank_cd(p.search, to_tsquery('simple', q)) FROM posts p, (
			SELECT string_agg(query, ' | ') AS q FROM (SELECT query FROM words UNION ALL SELECT ` + searchTerm + ` FROM typo_terms) AS queries
		) AS rank_query WHERE p.id = ranked.id) DESC, id
	LIMIT %[3]s)`

// searchFilter applies the filters before the LIMIT. If not, a page can have too few posts.
const searchFilter = `AND (
	SELECT true FROM (
		SELECT p.user_id, COALESCE(%[2]s, false) AS has_voted, ARRAY(
			SELECT tags.slug::text FROM post_tags
			INNER JOIN tags ON tags.id = post_tags.tag_id AND tags.tenant_id = post_tags.tenant_id
			WHERE post_tags.tenant_id = $1 AND post_tags.post_id = p.id %[1]s
		) AS tags
		FROM posts p WHERE p.id = t.id
	) AS q WHERE true %[3]s
)`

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

// searchSettings apply only to this search.
//   - Postgres sends a notice for each post when a search word is a stop word. The first line stops these notices.
//   - The search has many small steps. For a large tenant, Postgres can compile them first (jit), and that makes each search almost 1 second slower.
//   - A search with many common words can be slow, and all visitors can start it. Thus, Postgres stops a search that is too slow.
const searchSettings = `
	SET LOCAL client_min_messages = warning;
	SET LOCAL jit = off;
	SET LOCAL statement_timeout = %d`

// Without this, the time limit also stops the next statements of the same request.
const searchNoTimeout = "SET LOCAL statement_timeout = DEFAULT"

func selectPostsByWords(ctx context.Context, trx *dbx.Trx, tenant *entity.Tenant, user *entity.User, statuses []enum.PostStatus, text string, words []string, moderationFilter, condition, limit string, extraParams ...any) ([]*dbEntities.Post, error) {
	if _, err := trx.Execute(fmt.Sprintf(searchSettings, env.Config.SearchTimeout.Milliseconds())); err != nil {
		return nil, err
	}

	typed := typedText(text)
	params := append([]any{
		tenant.ID,
		pq.Array(statuses),
		pq.Array(words),
		pq.Array(cjkWords(words)),
		pq.Array(searchConfigs()),
		tenantSearchConfig(tenant),
		typed,
		notTextRunes.MatchString(typed),
	}, extraParams...)

	if condition != "" {
		tagCondition, hasVoted := postQueryUserParts(user)
		condition = fmt.Sprintf(searchFilter, tagCondition, hasVoted, condition)
	}
	approvalFilter := postApprovalFilter(user, moderationFilter)

	var ids []int64
	posts := []*dbEntities.Post{}
	err := trx.Scalar(pq.Array(&ids), fmt.Sprintf(searchRanking, searchVisiblePosts+approvalFilter, condition, limit), params...)
	if err == nil && len(ids) > 0 {
		err = trx.Select(&posts, buildPostQuery(user, "p.tenant_id = $1 AND p.id = ANY($2)", "AND post_id = ANY($2)", approvalFilter), tenant.ID, pq.Array(ids))
	}
	if err != nil {
		// Postgres gives the same error for the time limit and for a request that the client stopped. Only the time limit must be an error.
		if errors.Cause(err) == context.Canceled && ctx.Err() == nil {
			return nil, errors.New("search stopped after %s (SEARCH_TIMEOUT)", env.Config.SearchTimeout)
		}
		return nil, err
	}

	position := make(map[int]int, len(ids))
	for i, id := range ids {
		position[int(id)] = i
	}
	slices.SortFunc(posts, func(a, b *dbEntities.Post) int { return position[a.ID] - position[b.ID] })

	_, err = trx.Execute(searchNoTimeout)
	return posts, err
}

func findSimilarPosts(ctx context.Context, q *query.FindSimilarPosts) error {
	return using(ctx, func(trx *dbx.Trx, tenant *entity.Tenant, user *entity.User) error {
		words := withoutNoiseWords(SearchWords(q.Query), tenant.SearchNoiseWords)
		if len(words) == 0 {
			q.Result = []*entity.Post{}
			return nil
		}

		posts, err := selectPostsByWords(ctx, trx, tenant, user, []enum.PostStatus{
			enum.PostOpen,
			enum.PostStarted,
			enum.PostPlanned,
			enum.PostCompleted,
			enum.PostDeclined,
		}, q.Query, words, "", "", "5")
		if err != nil {
			return errors.Wrap(err, "failed to find similar posts")
		}

		q.Result = toPostModels(ctx, posts)
		return nil
	})
}

func searchPosts(ctx context.Context, q *query.SearchPosts) error {
	return using(ctx, func(trx *dbx.Trx, tenant *entity.Tenant, user *entity.User) error {
		if q.Limit != "all" {
			if _, err := strconv.Atoi(q.Limit); err != nil {
				q.Limit = "30"
			}
		}

		words := SearchWords(q.Query)
		if q.Query != "" && len(words) == 0 {
			q.Result = []*entity.Post{}
			return nil
		}

		tagsPlaceholder := 3
		if len(words) > 0 {
			tagsPlaceholder = 9
		}
		condition, statuses, sort := getViewData(*q, tagsPlaceholder)
		if q.MyPostsOnly && user != nil {
			condition += " AND user_id = " + strconv.Itoa(user.ID)
		}

		tags := []any{}
		if len(q.Tags) > 0 && !q.NoTagsOnly {
			tags = append(tags, pq.Array(q.Tags))
		}

		var posts []*dbEntities.Post
		var err error
		if len(words) > 0 {
			posts, err = selectPostsByWords(ctx, trx, tenant, user, statuses, q.Query, words, q.ModerationFilter, condition, q.Limit, tags...)
		} else {
			innerQuery := buildPostQuery(user, "p.tenant_id = $1 AND p.status = ANY($2)", "", postApprovalFilter(user, q.ModerationFilter))
			err = trx.Select(&posts, fmt.Sprintf(`
				SELECT * FROM (%s) AS q
				WHERE 1 = 1 %s
				ORDER BY %s DESC
				LIMIT %s
			`, innerQuery, condition, sort, q.Limit), append([]any{tenant.ID, pq.Array(statuses)}, tags...)...)
		}
		if err != nil {
			return errors.Wrap(err, "failed to search posts")
		}

		q.Result = toPostModels(ctx, posts)
		return nil
	})
}

func toPostModels(ctx context.Context, posts []*dbEntities.Post) []*entity.Post {
	models := make([]*entity.Post, len(posts))
	for i, post := range posts {
		models[i] = post.ToModel(ctx)
	}
	return models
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

// approvedOrOwnPosts is the condition for the posts a user sees when no moderation filter is applied:
// approved posts, plus their own posts that are still waiting for approval
func approvedOrOwnPosts(user *entity.User) string {
	if user != nil {
		return fmt.Sprintf("(p.is_approved = true OR p.user_id = %d)", user.ID)
	}
	return "p.is_approved = true"
}

func postQueryUserParts(user *entity.User) (tagCondition, hasVoted string) {
	tagCondition = "AND tags.is_public = true"
	if user != nil && user.IsCollaborator() {
		tagCondition = ""
	}
	hasVoted = "null"
	if user != nil {
		hasVoted = fmt.Sprintf("(SELECT true FROM post_votes WHERE post_id = p.id AND user_id = %d)", user.ID)
	}
	return tagCondition, hasVoted
}

func buildPostQuery(user *entity.User, filter, countFilter, approvalFilter string) string {
	tagCondition, hasVoted := postQueryUserParts(user)
	return fmt.Sprintf(sqlSelectPostsWhere, tagCondition, hasVoted, filter+approvalFilter, countFilter)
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
	} else {
		approvalFilter = " AND " + approvedOrOwnPosts(user)
	}

	return approvalFilter
}

// buildSinglePostQuery is used for fetching individual posts (by ID, slug, or number)
// Collaborators can view any post for moderation purposes
func buildSinglePostQuery(user *entity.User, filter string) string {
	if user != nil && user.IsCollaborator() {
		return buildPostQuery(user, filter, "", "")
	}
	return buildPostQuery(user, filter, "", postApprovalFilter(user, ""))
}
