package log_test

import (
	"testing"
	"time"

	"github.com/getfider/fider/app/models/dto"
	. "github.com/getfider/fider/app/pkg/assert"
	"github.com/getfider/fider/app/pkg/log"
)

// parseWithin fails the test instead of hanging when Parse doesn't return in time.
func parseWithin(t *testing.T, format string, props dto.Props) string {
	t.Helper()
	done := make(chan string, 1)
	go func() { done <- log.Parse(format, props, false) }()
	select {
	case s := <-done:
		return s
	case <-time.After(2 * time.Second):
		t.Fatalf("Parse did not return for format %q", format)
		return ""
	}
}

func TestParse_ReplacesPlaceholders(t *testing.T) {
	RegisterT(t)

	Expect(parseWithin(t, "Hello @{Name}, you are @{Age}", dto.Props{"Name": "Jon", "Age": 12})).Equals("Hello Jon, you are 12")
	Expect(parseWithin(t, "No props here", dto.Props{"Name": "Jon"})).Equals("No props here")
	Expect(parseWithin(t, "Hello @{Name}", dto.Props{})).Equals("Hello @{Name}")
	Expect(parseWithin(t, "Hello @{Missing}", dto.Props{"Name": "Jon"})).Equals("Hello <nil>")
	Expect(parseWithin(t, "Hello @{Name:red}", dto.Props{"Name": "Jon"})).Equals("Hello Jon")
}

func TestParse_DoesNotExpandPlaceholdersInsideValues(t *testing.T) {
	RegisterT(t)

	// A value that contains its own placeholder used to loop forever
	Expect(parseWithin(t, "@{Data}", dto.Props{"Data": "@{Data}"})).Equals("@{Data}")

	// A longer value used to grow the message on every pass until out of memory
	Expect(parseWithin(t, "@{Data}", dto.Props{"Data": "@{Data}xx"})).Equals("@{Data}xx")

	// Values are inserted as-is, even when they name another prop
	Expect(parseWithin(t, "@{A} and @{B}", dto.Props{"A": "@{B}", "B": "b"})).Equals("@{B} and b")
}
