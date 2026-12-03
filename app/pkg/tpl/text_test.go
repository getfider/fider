package tpl_test

import (
	"encoding/json"
	"testing"

	. "github.com/getfider/fider/app/pkg/assert"
	"github.com/getfider/fider/app/pkg/tpl"
)

func TestTextTemplate_Markdown(t *testing.T) {
	RegisterT(t)

	tmpl, err := tpl.GetTextTemplate("test", "{{ markdown .description }}")
	Expect(err).IsNil()

	for input, expected := range map[string]string{
		"**Tom & Jerry** integration":     "Tom &amp; Jerry integration",
		"Support `<details>` blocks":      "Support &lt;details&gt; blocks",
		"Hey <!channel> look":             "Hey &lt;!channel&gt; look",
		"Hey &lt;!channel&gt; look":       "Hey &lt;!channel&gt; look",
		"Hey `<!channel>` look":           "Hey &lt;!channel&gt; look",
		"Hi <img src=x onerror=alert(1)>": "Hi &lt;img src=x onerror=alert(1)&gt;",
	} {
		result, err := tpl.Execute(tmpl, map[string]any{"description": input})
		Expect(err).IsNil()
		Expect(result).Equals(expected)
	}
}

func TestTextTemplate_Markdown_QuotedAsJSON(t *testing.T) {
	RegisterT(t)

	tmpl, err := tpl.GetTextTemplate("test", `{"m": {{ quote (markdown .description) }}}`)
	Expect(err).IsNil()

	result, err := tpl.Execute(tmpl, map[string]any{"description": "Tom & Jerry\n\nUse `List<String>` > <!channel>"})
	Expect(err).IsNil()

	var payload map[string]string
	Expect(json.Unmarshal([]byte(result), &payload)).IsNil()
	Expect(payload["m"]).Equals("Tom &amp; Jerry\nUse List&lt;String&gt; &gt; &lt;!channel&gt;")
}

func TestTextTemplate_PlainText(t *testing.T) {
	RegisterT(t)

	tmpl, err := tpl.GetTextTemplate("test", "{{ plaintext .description }}")
	Expect(err).IsNil()

	for input, expected := range map[string]string{
		"**Tom & Jerry** integration":   "Tom & Jerry integration",
		"Support `<details>` blocks":    "Support <details> blocks",
		"Hey &lt;!channel&gt; look":     "Hey <!channel> look",
		"[Read more](https://fider.io)": "Read more",
		"First line\n\n\nSecond line":   "First line\nSecond line",
	} {
		result, err := tpl.Execute(tmpl, map[string]any{"description": input})
		Expect(err).IsNil()
		Expect(result).Equals(expected)
	}
}

func TestTextTemplate_Slack(t *testing.T) {
	RegisterT(t)

	tmpl, err := tpl.GetTextTemplate("test", "{{ slack .title }}")
	Expect(err).IsNil()

	for input, expected := range map[string]string{
		"<!channel> & <@U1>":                "&lt;!channel&gt; &amp; &lt;@U1&gt;",
		"<https://example.com|Click here>":  "&lt;https://example.com|Click here&gt;",
		"Tom &amp; Jerry":                   "Tom &amp;amp; Jerry",
		"*bold* _it_ ~st~ `c` \"q\" 'a' \\": "*bold* _it_ ~st~ `c` \"q\" 'a' \\",
		"Café :tada: 中文":                    "Café :tada: 中文",
		"":                                  "",
	} {
		result, err := tpl.Execute(tmpl, map[string]any{"title": input})
		Expect(err).IsNil()
		Expect(result).Equals(expected)
	}
}

func TestTextTemplate_PlainTextAndSlack_QuotedAsJSON(t *testing.T) {
	RegisterT(t)

	tmpl, err := tpl.GetTextTemplate("test", `{"content": {{ quote (plaintext .description) }}, "text": {{ quote (slack (plaintext .description)) }}}`)
	Expect(err).IsNil()

	result, err := tpl.Execute(tmpl, map[string]any{"description": "Run `echo \"C:\\temp\"`\n\nTom & Jerry > `List<String>` <!channel>"})
	Expect(err).IsNil()

	var payload map[string]string
	Expect(json.Unmarshal([]byte(result), &payload)).IsNil()
	Expect(payload["content"]).Equals("Run echo \"C:\\temp\"\nTom & Jerry > List<String> <!channel>")
	Expect(payload["text"]).Equals("Run echo \"C:\\temp\"\nTom &amp; Jerry &gt; List&lt;String&gt; &lt;!channel&gt;")
}

func TestTextTemplate_Quote_ControlCharactersAreValidJSON(t *testing.T) {
	RegisterT(t)

	// strconv.Quote wrote these as \v, \x00 and \x7f, which JSON rejects.
	for _, input := range []string{"a\vb", "a\x00b", "a\x7fb"} {
		tmpl, err := tpl.GetTextTemplate("test", `{"raw": {{ quote .description }}, "escaped": "{{ escape .description }}", "content": {{ quote (plaintext .description) }}}`)
		Expect(err).IsNil()

		result, err := tpl.Execute(tmpl, map[string]any{"description": input})
		Expect(err).IsNil()

		var payload map[string]string
		Expect(json.Unmarshal([]byte(result), &payload)).IsNil()
		Expect(payload["raw"]).Equals(input)
		Expect(payload["escaped"]).Equals(input)
	}
}

func TestTextTemplate_Slack_MustBeAppliedLast(t *testing.T) {
	RegisterT(t)

	render := func(text string) string {
		tmpl, err := tpl.GetTextTemplate("test", text)
		Expect(err).IsNil()
		result, err := tpl.Execute(tmpl, map[string]any{"title": "<!channel> Free pizza"})
		Expect(err).IsNil()
		return result
	}

	Expect(render(`{{ slack (plaintext .title) }}`)).Equals("&lt;!channel&gt; Free pizza")
	// plaintext decodes the entities again, so the mention would notify the channel.
	Expect(render(`{{ plaintext (slack .title) }}`)).Equals("<!channel> Free pizza")
}

func TestTextTemplate_Truncate(t *testing.T) {
	RegisterT(t)

	for length, expected := range map[int]string{
		10: "Hello W...",
		5:  "He...",
		3:  "...",
		2:  "He",
		0:  "",
		-1: "",
		50: "Hello World",
	} {
		tmpl, err := tpl.GetTextTemplate("test", "{{ truncate .title .length }}")
		Expect(err).IsNil()

		result, err := tpl.Execute(tmpl, map[string]any{"title": "Hello World", "length": length})
		Expect(err).IsNil()
		Expect(result).Equals(expected)
	}
}
