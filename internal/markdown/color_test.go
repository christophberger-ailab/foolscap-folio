package markdown

import (
	"strings"
	"testing"
)

// Issue #234: a span's text color is its color attribute, or the color of
// its style, as #rgb, #rrggbb or a web color name.
func TestAttrsColor(t *testing.T) {
	for in, want := range map[string]string{
		"{color=#d81a1a}":                   "d81a1a",
		"{color=#D81A1A}":                   "d81a1a",
		"{color=#f00}":                      "ff0000",
		"{color=Crimson}":                   "dc143c",
		"{color=rebeccapurple}":             "663399",
		`{style="color: navy"}`:             "000080",
		`{color=red style="color:blue"}`:    "0000ff",
		"{color=nocolor}":                   "",
		"{color=#12345}":                    "",
		`{color="red;background:url(x)"}`:   "",
		"{.pol}":                            "",
		"{foreground-color=red}":            "ff0000",
		"{color=red foreground-color=#00f}": "0000ff",
		"{background-color=red}":            "",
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

// A span's background color is its background-color attribute, or the
// background-color of its style.
func TestAttrsBackground(t *testing.T) {
	for in, want := range map[string]string{
		"{background-color=#ffd}":          "ffffdd",
		"{background-color=Yellow}":        "ffff00",
		`{style="background-color: navy"}`: "000080",
		"{color=red}":                      "",
		"{background-color=nocolor}":       "",
	} {
		a, _ := ParseAttrs(in)
		if got, ok := a.Background(); got != want || ok != (want != "") {
			t.Errorf("%s: Background() = %q, %v; want %q", in, got, ok, want)
		}
	}
}

func TestSpanForegroundAndBackgroundHTML(t *testing.T) {
	got := render(t, "[a]{foreground-color=red background-color=#ffd} [b]{background-color=nocolor}\n", Options{})
	for _, want := range []string{
		`<span style="color:#ff0000;background-color:#ffffdd">a</span>`,
		`<span data-background-color="nocolor">b</span>`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in\n%s", want, got)
		}
	}
}

// Issue #239: a callout's color (or foreground-color) colors its frame and
// its background-color the title's background, or the body's without a
// title; the website's CSS reads them as --callout and --callout-bg.
func TestCalloutColorHTML(t *testing.T) {
	got := render(t, ":::: callout background-color=gold\nNur im Leitstellen-Workspace verfügbar\n::::\n\n"+
		"::: {.callout-note foreground-color=navy background-color=nocolor}\nB\n:::\n\n::: callout-tip\nC\n:::\n", Options{})
	for _, want := range []string{
		`<div class="callout" style="--callout-bg:#ffd700">`,
		`<div class="callout callout-note" style="--callout:#000080">`,
		`<div class="callout callout-tip">`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in\n%s", want, got)
		}
	}
}
