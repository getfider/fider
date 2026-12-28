package tpl

import (
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"strings"
	"time"

	"github.com/getfider/fider/app/pkg/crypto"
	"github.com/getfider/fider/app/pkg/i18n"
	"github.com/microcosm-cc/bluemonday"
)

var strictHtmlPolicy = bluemonday.NewPolicy()

var templateFunctions = map[string]any{
	"stripHtml": func(input string) string {
		return strictHtmlPolicy.Sanitize(input)
	},
	// escapeHtml escapes plain text so it can be safely interpolated into a
	// string that is later marked as HTML (e.g. a translation piped to "html").
	"escapeHtml": func(input string) string {
		return template.HTMLEscapeString(input)
	},
	"html": func(input string) template.HTML {
		return template.HTML(input)
	},
	"md5": func(input string) string {
		return crypto.MD5(input)
	},
	"lower": func(input string) string {
		return strings.ToLower(input)
	},
	"upper": func(input string) string {
		return strings.ToUpper(input)
	},
	"translate": func(input string, params ...i18n.Params) string {
		return "This is overwritten later on..."
	},
	"markdown": func(input string) template.HTML {
		// Markdown rendering needs the tenant from the context to resolve the
		// allowed URL schemes, so this is overwritten per render in Render.
		return ""
	},
	"dict": func(values ...any) map[string]any {
		if len(values)%2 != 0 {
			panic(errors.New("invalid dictionary call"))
		}

		dict := make(map[string]any)
		for i := 0; i < len(values); i += 2 {
			var key string
			switch v := values[i].(type) {
			case string:
				key = v
			default:
				panic(errors.New("invalid dictionary key"))
			}
			dict[key] = values[i+1]
		}
		return dict
	},
	"format": func(format string, date time.Time) string {
		return date.Format(format)
	},
	"quote": func(text any) string {
		return quote(text)
	},
	"escape": func(text any) string {
		quoted := quote(text)
		return quoted[1 : len(quoted)-1]
	},
	"truncate": func(input string, length int) string {
		runes := []rune(input)
		if len(runes) <= length {
			return input
		}
		// Too short to fit "...": cut without it rather than slicing out of range.
		if length < 3 {
			return string(runes[:max(length, 0)])
		}
		return string(runes[:length-3]) + "..."
	},
}

// quote returns text as a JSON string. strconv.Quote is not used because it
// writes escapes such as \v and \x00 that are not valid JSON.
func quote(text any) string {
	var buf strings.Builder
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	// encoding a string cannot fail: invalid UTF-8 is replaced with U+FFFD.
	_ = enc.Encode(fmt.Sprintf("%v", text))
	return strings.TrimSuffix(buf.String(), "\n")
}
