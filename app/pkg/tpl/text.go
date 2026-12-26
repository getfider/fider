package tpl

import (
	"html"
	"strings"
	"text/template"

	"github.com/getfider/fider/app/pkg/markdown"
)

// slackEscaper escapes the three characters Slack's message formatting treats as
// control characters, see https://docs.slack.dev/messaging/formatting-message-text
var slackEscaper = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;")

func GetTextTemplate(name string, rawText string) (*template.Template, error) {
	tpl, err := template.New(name).Funcs(templateFunctions).Funcs(template.FuncMap{
		"markdown": func(input string) string {
			// Kept HTML-escaped: webhook destinations such as Slack read "<...>" as
			// control sequences, and HTML destinations must not receive raw tags.
			return html.EscapeString(markdown.PlainText(input))
		},
		// plaintext returns the text as typed (e.g. "Tom & Jerry"), escaped for no
		// destination: wrap it in quote for JSON, or in slack for Slack.
		"plaintext": markdown.PlainText,
		// slack keeps user input such as "<!channel>" or "<https://url|label>" from
		// being read as a Slack mention or link.
		"slack": slackEscaper.Replace,
	}).Parse(rawText)
	if err != nil {
		return nil, err
	}

	return tpl, nil
}

func Execute(tmpl *template.Template, data any) (string, error) {
	builder := &strings.Builder{}
	if err := tmpl.Execute(builder, data); err != nil {
		return "", err
	}
	return builder.String(), nil
}
