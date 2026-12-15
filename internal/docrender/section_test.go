package docrender

import (
	"context"
	"maps"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/christophberger-ailab/foolscap-folio/internal/markdown"
)

// A book flattened by folio has its preliminaries, a contents marker, and
// sections in divs of their own (issue #96).
const book = "# Book {#b}\n\nPrelims.\n\n## Foreword\n\n::: folio-toc\n:::\n\n" +
	":::: folio-section\n# Part One\n\nIntro.\n\n## Intro detail\n::::\n\n# Chapter One\n\n## Chapter detail\n"

func bookBlocks(t *testing.T) []Block {
	t.Helper()
	d := markdown.Parse([]byte(book))
	d.Prepare(markdown.Options{})
	bb, err := FromMarkdown(d)
	if err != nil {
		t.Fatal(err)
	}
	return bb
}

func TestSectionAndContentsMarker(t *testing.T) {
	bb := bookBlocks(t)
	prelims, rest := splitTOC(bb)
	if len(prelims) != 3 || text(prelims[1].Runs) != "Prelims." {
		t.Fatalf("prelims = %+v", prelims)
	}
	var got []string
	for _, b := range rest {
		if b.Section {
			got = append(got, text(b.Runs))
		}
	}
	if len(got) != 3 || got[0] != "Part One" || got[2] != "Intro detail" {
		t.Errorf("section blocks = %q", got)
	}
	// The contents list the section's title, not its intro's headings,
	// and nothing of the preliminaries.
	var toc []string
	for _, e := range tocEntries(rest) {
		toc = append(toc, e.title)
	}
	if want := []string{"Part One", "Chapter One", "Chapter detail"}; len(toc) != 3 || toc[0] != want[0] || toc[1] != want[1] || toc[2] != want[2] {
		t.Errorf("contents = %q, want %q", toc, want)
	}
	// Without a marker the contents come first, as before.
	if p, r := splitTOC(rest); p != nil || len(r) != len(rest) {
		t.Errorf("without a marker: prelims %v", p)
	}
}

// A section's headings are set in the section's font roles.
func TestSectionHeadingRoles(t *testing.T) {
	_, rest := splitTOC(bookBlocks(t))
	w := testWriter(t)
	w.sizes = map[string]float64{"section-h1": 30, "h1": 20}
	roles := map[string]string{}
	w.trace = func(line []piece) {
		var s string
		for _, p := range line {
			s += p.Text
		}
		roles[strings.TrimSpace(s)] = line[0].Role
	}
	if err := w.body(rest); err != nil {
		t.Fatal(err)
	}
	for text, want := range map[string]string{
		"Part One": "section-h1", "Intro detail": "section-h2", "Chapter One": "h1", "Chapter detail": "h2", "Intro.": "",
	} {
		if roles[text] != want {
			t.Errorf("%q in role %q, want %q (%v)", text, roles[text], want, roles)
		}
	}
}

// The whole layout runs with preliminaries before the contents.
func TestPDFWithPreliminaries(t *testing.T) {
	d := markdown.Parse([]byte(book))
	d.Prepare(markdown.Options{})
	out := filepath.Join(t.TempDir(), "b.pdf")
	if err := PDFMarkdown(context.Background(), out, d, Options{TOC: true, Cover: Cover{Image: coverPNG(t)}}); err != nil {
		t.Fatal(err)
	}
}

// A section's title starts a page of its own and is set larger than a
// chapter's, unless the brand sets its size (issue #124).
func TestSectionTitleOpensAPageInALargerSize(t *testing.T) {
	d := markdown.Parse([]byte("# Chapter Zero\n\nText.\n\n:::: folio-section\n# Part One\n\nIntro.\n::::\n\n# Chapter One\n"))
	d.Prepare(markdown.Options{})
	bb, err := FromMarkdown(d)
	if err != nil {
		t.Fatal(err)
	}
	w := testWriter(t)
	if err := w.body(bb); err != nil {
		t.Fatal(err)
	}
	pages := map[string]int{}
	for _, h := range w.headings {
		pages[h.title] = h.page
	}
	if pages["Chapter Zero"] != 1 || pages["Part One"] != 2 || pages["Chapter One"] != 2 {
		t.Errorf("pages = %v, want the section on a page of its own", pages)
	}
	var part, chapter Block
	for _, b := range bb {
		switch text(b.Runs) {
		case "Part One":
			part = b
		case "Chapter One":
			chapter = b
		}
	}
	if s, c := w.headingSize(part), w.headingSize(chapter); s != c*sectionScale || s != 28 {
		t.Errorf("section title in %vpt, chapter title in %vpt", s, c)
	}
	if w.sizes = map[string]float64{"h1": 30}; w.headingSize(part) != 40 {
		t.Errorf("section title not larger than the brand's h1: %v", w.headingSize(part))
	}
	w.sizes = map[string]float64{"section-h1": 40}
	if s := w.headingSize(part); s != 40 {
		t.Errorf("brand's section size not taken: %v", s)
	}
}

// The page footer is drawn below the text of every page it is given,
// without starting pages of its own (issue #124).
func TestFooterOnEveryPage(t *testing.T) {
	f := markdown.Parse([]byte("Version **dev** · [site](https://example.com)"))
	f.Prepare(markdown.Options{})
	bb, err := FromMarkdown(f)
	if err != nil {
		t.Fatal(err)
	}
	w := testWriter(t)
	w.newPage()
	w.newPage()
	var lines []string
	w.trace = func(line []piece) {
		var s string
		used := 0.0
		for _, p := range line {
			s += p.Text
			used += p.width
		}
		lines = append(lines, s)
		if w.y < pageH-margin {
			t.Errorf("footer drawn at %v, in the text area", w.y)
		}
		// Centered (issue #224).
		if l, r := w.x-margin, pageW-margin-(w.x+used); math.Abs(l-r) > 0.01 {
			t.Errorf("footer not centered: %v left, %v right", l, r)
		}
	}
	if err := w.footer(bb, 2, 3); err != nil {
		t.Fatal(err)
	}
	if len(lines) != 2 || strings.TrimSpace(lines[0]) != "Version dev · site" {
		t.Errorf("footer lines = %q, want one on each of pages 2 and 3", lines)
	}
	if w.page != 3 {
		t.Errorf("the footer added pages: %d", w.page)
	}
}

// The page number sits at the outer edge: right on odd pages, left on even
// ones (issue #224).
func TestPageNumberAtTheOuterEdge(t *testing.T) {
	const width = 10.0
	if x := pageNumberX(3, width); x != pageW-margin-width {
		t.Errorf("odd page: x = %v, want %v", x, pageW-margin-width)
	}
	if x := pageNumberX(2, width); x != margin {
		t.Errorf("even page: x = %v, want %v", x, margin)
	}
}

// A volume's title opens a page and is set larger than a section's; the
// headings of its preliminaries stay out of the contents (issue #273).
func TestVolumeTitle(t *testing.T) {
	d := markdown.Parse([]byte("::: folio-toc\n:::\n\n:::: folio-volume\n# User {#u}\n\n## Welcome {#w}\n::::\n\n" +
		":::: folio-section\n# Part One {#p}\n::::\n\n# Chapter One {#c}\n\n:::: folio-volume\n# Admin {#a}\n::::\n"))
	d.Prepare(markdown.Options{})
	bb, err := FromMarkdown(d)
	if err != nil {
		t.Fatal(err)
	}
	_, rest := splitTOC(bb)
	var toc []string
	for _, e := range tocEntries(rest) {
		toc = append(toc, e.title)
	}
	if want := []string{"User", "Part One", "Chapter One", "Admin"}; strings.Join(toc, "|") != strings.Join(want, "|") {
		t.Errorf("contents %q, want %q", toc, want)
	}
	w := testWriter(t)
	if err := w.body(rest); err != nil {
		t.Fatal(err)
	}
	pages := map[string]int{}
	for _, h := range w.headings {
		pages[h.title] = h.page
	}
	if pages["User"] != 1 || pages["Part One"] != 2 || pages["Chapter One"] != 2 || pages["Admin"] != 3 {
		t.Errorf("pages %v, want each volume on a page of its own", pages)
	}
	sizes := map[string]float64{}
	for _, b := range rest {
		sizes[text(b.Runs)] = w.headingSize(b)
	}
	if v, s := sizes["User"], sizes["Part One"]; math.Abs(v-s*sectionScale) > 1e-9 {
		t.Errorf("volume title in %vpt, section title in %vpt", v, s)
	}
}

// Each volume of a bundle opens on its book's cover, a page of its own
// without page number or footer, before the volume's title (issue #279).
func TestVolumeCovers(t *testing.T) {
	d := markdown.Parse([]byte(":::: folio-volume\n# User {#u}\n\n## Welcome {#w}\n::::\n\n" +
		":::: folio-section\n# Part One {#p}\n::::\n\n# Chapter One {#c}\n\n:::: folio-volume\n# Admin {#a}\n::::\n"))
	d.Prepare(markdown.Options{})
	bb, err := FromMarkdown(d)
	if err != nil {
		t.Fatal(err)
	}
	w := testWriter(t)
	w.volumes = []Cover{
		{Title: CoverText{Text: "User Guide", Size: 36, X: 0.1, Y: 0.3, W: 0.8}},
		{Title: CoverText{Text: "Admin Guide", Size: 36, X: 0.1, Y: 0.3, W: 0.8}},
	}
	if err := w.body(bb); err != nil {
		t.Fatal(err)
	}
	pages := map[string]int{}
	for _, h := range w.headings {
		pages[h.title] = h.page
	}
	if pages["User"] != 2 || pages["Part One"] != 3 || pages["Chapter One"] != 3 || pages["Admin"] != 5 {
		t.Errorf("pages %v, want each volume after its cover", pages)
	}
	if !maps.Equal(w.covers, map[int]bool{1: true, 4: true}) {
		t.Errorf("cover pages %v, want 1 and 4", w.covers)
	}
	if len(w.volumes) != 0 {
		t.Errorf("%d covers left over", len(w.volumes))
	}

	out := filepath.Join(t.TempDir(), "bundle.pdf")
	covers := []Cover{{Title: CoverText{Text: "User Guide", Size: 36}}, {Title: CoverText{Text: "Admin Guide", Size: 36}}}
	if err := PDF(out, nil, Options{Markdown: d, Volumes: covers}); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(out)
	if n := strings.Count(string(b), "/Type /Page\n"); n != 5 {
		t.Errorf("%d pages, want 5", n)
	}
	if err := PDF(out, nil, Options{Markdown: d, Volumes: append(covers, covers[0])}); err == nil {
		t.Error("no error for a cover without a volume")
	}
}
