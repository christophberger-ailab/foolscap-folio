package docrender

import (
	"fmt"
	"strings"
	"testing"

	"github.com/christophberger-ailab/foolscap-folio/internal/markdown"
)

// lines lays out runs as one paragraph of the given width and returns the
// text of each line.
func lines(t *testing.T, runs []Run, width float64) []string {
	t.Helper()
	w := testWriter(t)
	var out []string
	w.trace = func(line []piece) {
		var s strings.Builder
		for _, p := range line {
			s.WriteString(p.Text)
		}
		out = append(out, strings.TrimSpace(s.String()))
	}
	if err := w.paragraph(runs, 11, margin, width); err != nil {
		t.Fatal(err)
	}
	return out
}

func width(t *testing.T, s string) float64 {
	t.Helper()
	cw, err := testWriter(t).measure(Run{Text: s}, 11)
	if err != nil {
		t.Fatal(err)
	}
	return cw
}

func TestQuoteMarksStayWithTheirWord(t *testing.T) {
	// Pandoc's Quoted becomes separate runs for the marks.
	runs := []Run{{Text: "a longer lead-in "}, {Text: "“"}, {Text: "word"}, {Text: "”"}, {Text: " end"}}
	for _, fits := range []string{"a longer lead-in “", "a longer lead-in “word"} {
		got := lines(t, runs, width(t, fits)+0.1)
		if len(got) != 2 || got[0] != "a longer lead-in" || got[1] != "“word” end" {
			t.Errorf("width of %q: lines %q, want [a longer lead-in “word” end]", fits, got)
		}
	}
}

func TestEmphasisTouchingTextIsOneWord(t *testing.T) {
	runs := []Run{{Text: "see "}, {Text: "bold", Bold: true}, {Text: "."}}
	got := lines(t, runs, width(t, "see bold")+0.1)
	if len(got) != 2 || got[1] != "bold." {
		t.Errorf("lines %q, want [see bold.]", got)
	}
}

func TestEmojiUseEmojiFont(t *testing.T) {
	var got []string
	for _, s := range testWriter(t).fonts.segments("ok 👍🏽 ❤️ 👨‍👩‍👧", "regular") {
		got = append(got, s.font.name+":"+s.text)
	}
	want := []string{"regular:ok ", "emoji:👍", "regular: ", "emoji:❤", "regular: ", "emoji:👨👩👧"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("segments %q, want %q", got, want)
	}
	// Measured with the emoji font, an emoji is wider than the space gopdf
	// would substitute for a missing glyph.
	if e, s := width(t, "👍"), width(t, " "); e <= 2*s {
		t.Errorf("emoji width %v, space %v", e, s)
	}
}

func TestSingleQuotes(t *testing.T) {
	q := func(kind string) string {
		runs, err := inlines([]Node{{T: "Quoted", C: []byte(`[{"t":"` + kind + `"},[{"t":"Str","c":"x"}]]`)}}, Run{})
		if err != nil {
			t.Fatal(err)
		}
		return text(runs)
	}
	if got := q("SingleQuote"); got != "‘x’" {
		t.Errorf("single: %q", got)
	}
	if got := q("DoubleQuote"); got != "“x”" {
		t.Errorf("double: %q", got)
	}
}

// Issue #234: a span's color attribute colors its text in the PDF; a link
// keeps its own color.
func TestSpanColor(t *testing.T) {
	d := markdown.Parse([]byte("A [red [link](https://x.org)]{color=#d81a1a}\n"))
	bb, err := FromMarkdown(d)
	if err != nil {
		t.Fatal(err)
	}
	p := newPalette(Colors{})
	var got []string
	for _, r := range bb[0].Runs {
		got = append(got, fmt.Sprintf("%s:%v", r.Text, p.of(r)))
	}
	want := "A :[30 35 42] red :[216 26 26] link:[24 84 139]"
	if s := strings.Join(got, " "); s != want {
		t.Errorf("runs %s, want %s", s, want)
	}
}

// A span's background-color is carried to its runs; foreground-color is
// color.
func TestSpanBackgroundColor(t *testing.T) {
	d := markdown.Parse([]byte("[a *b*]{foreground-color=red background-color=#ffd} c\n"))
	bb, err := FromMarkdown(d)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, r := range bb[0].Runs {
		if r.Text == "" {
			continue
		}
		got = append(got, r.Text+":"+r.Color+"/"+r.Background)
	}
	want := "a :ff0000/ffffdd b:ff0000/ffffdd  c:/"
	if s := strings.Join(got, " "); s != want {
		t.Errorf("runs %q, want %q", s, want)
	}
}

// Issue #258: a line never breaks at a non-breaking space.
func TestNoBreakAtNonBreakingSpace(t *testing.T) {
	got := lines(t, []Run{{Text: "aaa bbb ccc"}}, width(t, "aaa bbb")+0.1)
	if len(got) != 2 || got[0] != "aaa" || got[1] != "bbb ccc" {
		t.Errorf("lines %q, want [aaa bbb ccc]", got)
	}
	wrapped, err := testWriter(t).wrap("aaa bbb ccc", Run{}, 11, width(t, "aaa bbb")+0.1)
	if err != nil {
		t.Fatal(err)
	}
	if len(wrapped) != 2 || wrapped[1] != "bbb ccc" {
		t.Errorf("wrapped %q", wrapped)
	}
	if width(t, " ") != width(t, " ") {
		t.Error("a non-breaking space is not as wide as a space")
	}
}
