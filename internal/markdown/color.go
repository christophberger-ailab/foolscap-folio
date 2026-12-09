package markdown

import (
	"fmt"
	"strconv"
	"strings"

	"golang.org/x/image/colornames"
)

// Color returns the text color the attributes give, as rrggbb: the color
// or foreground-color attribute or the color of the style, whichever comes
// later, written as #rgb, #rrggbb or a web color name (issue #234). ok is
// false for none and for a value that is not a color.
func (a Attrs) Color() (string, bool) {
	return hexColor(a.Style("color", "foreground-color"))
}

// Background returns the background color the attributes give, as
// rrggbb, read as Color reads the text color.
func (a Attrs) Background() (string, bool) {
	return hexColor(a.Style("background-color"))
}

// hexColor reads #rgb, #rrggbb or a web color name as rrggbb; the names
// are SVG's and CSS's, which adds rebeccapurple.
func hexColor(s string) (string, bool) {
	s = strings.ToLower(strings.TrimSpace(s))
	if s == "rebeccapurple" {
		return "663399", true
	}
	if c, ok := colornames.Map[s]; ok {
		return fmt.Sprintf("%02x%02x%02x", c.R, c.G, c.B), true
	}
	h, ok := strings.CutPrefix(s, "#")
	if !ok || len(h) != 3 && len(h) != 6 {
		return "", false
	}
	if _, err := strconv.ParseUint(h, 16, 32); err != nil {
		return "", false
	}
	if len(h) == 3 {
		h = string([]byte{h[0], h[0], h[1], h[1], h[2], h[2]})
	}
	return h, true
}
