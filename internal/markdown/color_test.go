package markdown

import (
	"strings"
	"testing"
)

// Issue #234: a span's text color is its color attribute, or the color of
// its style, as #rgb, #rrggbb or a web color name.
func TestAttrsColor(t *testing.T) {
	for in, want := range map[string]string{
		"{color=#d81a1a}":                 "d81a1a",
		"{color=#D81A1A}":                 "d81a1a",
		"{color=#f00}":                    "ff0000",
		"{color=Crimson}":                 "dc143c",
		"{color=rebeccapurple}":           "663399",
		`{style="color: navy"}`:           "000080",
		`{color=red style="color:blue"}`:  "0000ff",
		"{color=nocolor}":                 "",
		"{color=#12345}":                  "",
		`{color="red;background:url(x)"}`: "",
		"{.pol}":                          "",
	} {
		a, _ := ParseAttrs(in)
		if got, ok := a.Color(); got != want || ok != (want != "") {
			t.Errorf("%s: Color() = %q, %v; want %q", in, got, ok, want)
		}
	}
}

func TestSpanColorHTML(t *testing.T) {
	got := render(t, "A [red]{color=#d81a1a} and [blue]{.x color=blue style=\"font-weight:bold\"} and [bad]{color=nocolor}.\n", Options{})
	for _, want := range []string{
		`<span style="color:#d81a1a">red</span>`,
		`<span class="x" style="color:#0000ff;font-weight:bold">blue</span>`,
		`<span data-color="nocolor">bad</span>`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in\n%s", want, got)
		}
	}
}
