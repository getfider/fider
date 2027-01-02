package postgres

import (
	"context"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"

	"github.com/getfider/fider/app/models/enum"
	"github.com/getfider/fider/app/models/query"
	"github.com/getfider/fider/app/pkg/web"
	"golang.org/x/text/unicode/norm"
)

// notTextRunes matches any character that is NOT a Unicode letter (\p{L}), mark (\p{M}), number (\p{N}) or space.
// Without the marks, a word with an accent or vowel sign breaks into parts (Thai, Hindi, Arabic).
// This allows both Latin and non-Latin scripts to be preserved for full-text search.
var notTextRunes = regexp.MustCompile(`[^\p{L}\p{M}\p{N} ]+`)

// A word of only marks becomes empty when the accents go away, and an empty word is in each post.
var letterOrNumber = regexp.MustCompile(`[\p{L}\p{N}]`)

var cjkRunes = regexp.MustCompile(`[\p{Han}\p{Hiragana}\p{Katakana}\p{Hangul}]`)

// Each search word makes the search slower, thus a search uses only the first words.
const maxSearchWords = 20

// SearchWords gives the different words of a search text. Each word is safe to use in to_tsquery.
func SearchWords(input string) []string {
	words := []string{}
	for _, word := range splitWords(input) {
		if len(words) < maxSearchWords && letterOrNumber.MatchString(word) && !slices.Contains(words, word) {
			words = append(words, word)
		}
	}
	return words
}

func splitWords(input string) []string {
	// NFC gives each letter one form, thus two ways to type the same letter find the same posts.
	input = notTextRunes.ReplaceAllString(norm.NFC.String(SanitizeString(input)), " ")
	return strings.Fields(strings.ToLower(input))
}

// typedText keeps the special characters, but not the marks at the end of a sentence. Thus, "Dark mode?" is the same title as "Dark mode".
func typedText(input string) string {
	return strings.TrimRight(strings.Join(strings.Fields(norm.NFC.String(SanitizeString(input))), " "), " .,;:!?")
}

func cjkWords(words []string) []bool {
	cjk := make([]bool, len(words))
	for i, word := range words {
		cjk[i] = cjkRunes.MatchString(word)
	}
	return cjk
}

// SanitizeString converts input to another string that only contains utf-8 characters and not-null characters
func SanitizeString(input string) string {
	input = strings.ReplaceAll(input, "\u0000", "")
	return strings.ToValidUTF8(input, "")
}

func getViewData(query query.SearchPosts, tagsPlaceholder int) (string, []enum.PostStatus, string) {
	var (
		condition string
		sort      string
	)
	statusFilters := query.Statuses
	if len(statusFilters) == 0 {
		// Use a sensible default list of status filters
		statusFilters = []enum.PostStatus{
			enum.PostOpen,
			enum.PostStarted,
			enum.PostPlanned,
		}
	}

	if query.MyVotesOnly {
		condition = "AND has_voted = true"
	}

	switch query.View {
	case "recent":
		sort = "id"
	case "most-wanted":
		sort = "votes_count"
	case "most-discussed":
		sort = "comments_count"
	case "my-votes":
		// Deprecated: You can instead filter on my votes only for more flexibility than using this view.
		condition = "AND has_voted = true"
		sort = "id"
	case "planned":
		// Deprecated: Use status filters instead
		sort = "response_date"
		statusFilters = []enum.PostStatus{enum.PostPlanned}
	case "started":
		// Deprecated: Use status filters instead
		sort = "response_date"
		statusFilters = []enum.PostStatus{enum.PostStarted}
	case "completed":
		// Deprecated: Use status filters instead
		sort = "response_date"
		statusFilters = []enum.PostStatus{enum.PostCompleted}
	case "declined":
		// Deprecated: Use status filters instead
		sort = "response_date"
		statusFilters = []enum.PostStatus{enum.PostDeclined}
	case "all":
		sort = "id"
		statusFilters = []enum.PostStatus{
			enum.PostOpen,
			enum.PostStarted,
			enum.PostPlanned,
			enum.PostCompleted,
			enum.PostDeclined,
		}
	case "trending":
		fallthrough
	default:
		sort = "((COALESCE(recent_votes_count, 0)*5 + COALESCE(recent_comments_count, 0) *3)-1) / pow((EXTRACT(EPOCH FROM current_timestamp - created_at)/3600) + 2, 1.4)"
	}

	if query.NoTagsOnly {
		// NoTagsOnly takes precedence: combining "untagged" with specific tag
		// filters produces contradictory SQL that always returns zero rows.
		query.Tags = nil
		condition += " AND tags = '{}'"
	}

	if len(query.Tags) > 0 {
		condition += fmt.Sprintf(" AND tags && $%d", tagsPlaceholder)
	}
	return condition, statusFilters, sort
}

func buildAvatarURL(ctx context.Context, avatarType enum.AvatarType, id int, name, avatarBlobKey string) string {
	if name == "" {
		name = "-"
	}

	if avatarType == enum.AvatarTypeCustom {
		return web.AssetsURL(ctx, "/static/images/%s", avatarBlobKey)
	} else {
		return web.AssetsURL(ctx, "/static/avatars/%s/%d/%s", avatarType.String(), id, url.PathEscape(name))
	}
}
