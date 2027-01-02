package log

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/getfider/fider/app/models/dto"
	"github.com/getfider/fider/app/pkg/color"
)

var placeholderFinder = regexp.MustCompile("@{.*?}")

// Parse is used to merge props into format and return a text message.
// It is a single pass: placeholders inside inserted values are never expanded, so a value
// containing "@{...}" can't make it loop or grow forever.
func Parse(format string, props dto.Props, colorize bool) string {
	if len(props) == 0 {
		return format
	}

	return placeholderFinder.ReplaceAllStringFunc(format, func(ph string) string {
		phContent := ph[2 : len(ph)-1]
		value := props[phContent]
		if phSeparatorIdx := strings.Index(phContent, ":"); phSeparatorIdx >= 0 {
			phName := phContent[:phSeparatorIdx]
			phColor := phContent[phSeparatorIdx+1:]
			value = props[phName]
			if colorize {
				value = color.FromName(phColor, value)
			}
		}
		return fmt.Sprintf("%v", value)
	})
}
