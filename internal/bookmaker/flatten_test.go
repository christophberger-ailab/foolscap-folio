package bookmaker

import (
	"os"
	"strings"
	"testing"
)

const (
	goldenPath       = "../../testdata/book.golden.qmd"
	slidesGoldenPath = "../../testdata/slides.golden.qmd"
)

func flattenTestBook(t *testing.T) *Result {
	t.Helper()
	root := loadTestTree(t)
	res, err := Flatten(root, Options{
		ProjectRoot:   testProject,
		RewriteLinks:  true,
		WrapAudience:  true,
		ExtractSlides: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	return res
}

// TestFlattenGolden compares the two flattened documents of the fixture book
// against checked-in expectations. Run `go test ./... -update` to refresh
// them after an intentional change.
func TestFlattenGolden(t *testing.T) {
	res := flattenTestBook(t)

	for _, tc := range []struct{ path, got string }{
		{goldenPath, res.Content},
		{slidesGoldenPath, res.Slides},
	} {
		if *update {
			if err := os.WriteFile(tc.path, []byte(tc.got), 0o644); err != nil {
				t.Fatal(err)
			}
			t.Logf("%s updated", tc.path)
			continue
		}

		want, err := os.ReadFile(tc.path)
		if err != nil {
			t.Fatal(err)
		}
		if tc.got != string(want) {
			t.Errorf("output differs from %s\n--- got ---\n%s", tc.path, tc.got)
		}
	}
}

func TestFlattenStats(t *testing.T) {
	res := flattenTestBook(t)

	if res.Pages != 8 {
		t.Errorf("Pages = %d, want 8", res.Pages)
	}
	if res.Links != 1 {
		t.Errorf("Links = %d, want 1", res.Links)
	}
	if res.SlideBlocks != 3 {
		t.Errorf("SlideBlocks = %d, want 3", res.SlideBlocks)
	}
	if len(res.Warnings) != 0 {
		t.Errorf("unexpected warnings: %v", res.Warnings)
	}
}

// TestFlattenHasNoFrontMatter guards the fix for a Quarto trap: when the
// document is pulled into a chapter with `{{< include >}}`, Quarto scans the
// merged chapter for its opening heading line by line. An inlined
// front-matter block's closing `---` reads as a Setext underline, and the
// book comes out titled `title: <the included document's title>`.
func TestFlattenHasNoFrontMatter(t *testing.T) {
	res := flattenTestBook(t)

	for _, doc := range []string{res.Content, res.Slides} {
		if strings.HasPrefix(doc, "---") {
			t.Errorf("the document starts with front matter:\n%s", firstLines(doc, 4))
		}
		if strings.Contains(doc, "title:") {
			t.Errorf("the document declares a title:\n%s", doc)
		}
	}
}

// TestFlattenBookTitleIsUnnumbered checks that the document's first level-1
// heading names the book rather than chapter 1, and so is excluded from the
// chapter numbering, while the chapters themselves are not.
func TestFlattenBookTitleIsUnnumbered(t *testing.T) {
	res := flattenTestBook(t)

	if !strings.Contains(res.Content, "# Test Book {#bm-book .unnumbered}") {
		t.Errorf("the book title heading is not unnumbered:\n%s", res.Content)
	}
	if strings.Count(res.Content, ".unnumbered") != 1 {
		t.Errorf("only the book title may be unnumbered:\n%s", res.Content)
	}
	if !strings.Contains(res.Content, "# Erster Abschnitt {#bm-book-erster}") {
		t.Errorf("a chapter lost its numbering:\n%s", res.Content)
	}
}

// TestFlattenBookTitleIsUnnumberedWhenGenerated covers the other shape: a
// book root whose body never spells out its title, so the title heading is
// generated rather than found.
func TestFlattenBookTitleIsUnnumberedWhenGenerated(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir+"/_quarto.yml", "project:\n  type: website\n")
	writeFile(t, dir+"/book/index.qmd", "---\ntitle: Das Buch\n---\n\n## Ein Abschnitt\n")

	root, err := LoadTree(dir+"/book", dir, quarto)
	if err != nil {
		t.Fatal(err)
	}
	res, err := Flatten(root, Options{ProjectRoot: dir})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(res.Content, "# Das Buch {#bm-book .unnumbered}") {
		t.Errorf("generated book title is not unnumbered:\n%s", res.Content)
	}
}

func TestFlattenTitleFromRootIndex(t *testing.T) {
	res := flattenTestBook(t)
	if !containsHeading(res.Content, "# ", "Test Book") {
		t.Errorf("book title heading missing:\n%s", firstLines(res.Content, 4))
	}
}

func TestFlattenTitleOverride(t *testing.T) {
	root := loadTestTree(t)
	res, err := Flatten(root, Options{ProjectRoot: testProject, Title: "Andere: Überschrift"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(res.Content, "# Andere: Überschrift {#bm-book .unnumbered}") {
		t.Errorf("title not overridden:\n%s", firstLines(res.Content, 4))
	}
	if strings.Contains(res.Content, "# Test Book") {
		t.Errorf("the original title survived:\n%s", firstLines(res.Content, 4))
	}
}

// TestFlattenSlidesLeaveTheBook checks the split: the book keeps every div
// except `::: slide`, and the slide content turns up in the deck instead.
func TestFlattenSlidesLeaveTheBook(t *testing.T) {
	res := flattenTestBook(t)

	for _, marker := range []string{"::: slide", "nur für Folien", "Sprechernotizen", "Folie nur für die Feuerwehr"} {
		if strings.Contains(res.Content, marker) {
			t.Errorf("slide content %q stayed in the book:\n%s", marker, res.Content)
		}
	}
	for _, marker := range []string{"nur für Folien", "Sprechernotizen", "Folie nur für die Feuerwehr"} {
		if !strings.Contains(res.Slides, marker) {
			t.Errorf("slide content %q is missing from the deck:\n%s", marker, res.Slides)
		}
	}
	// The fences are what is dropped, not the divs nested inside a slide.
	if strings.Contains(res.Slides, "::: slide") {
		t.Errorf("the deck still carries slide fences:\n%s", res.Slides)
	}
	if !strings.Contains(res.Slides, ":::: {.notes}") {
		t.Errorf("a div nested in a slide was dropped:\n%s", res.Slides)
	}
	// Prose divs belong to the book alone.
	if strings.Contains(res.Slides, "::: explanation") {
		t.Errorf("book content leaked into the deck:\n%s", res.Slides)
	}
	if !balanced(res.Slides) {
		t.Errorf("the deck is not balanced:\n%s", res.Slides)
	}
}

// TestFlattenSlideHeadingsAreUntouched guards what a deck is made of: its
// headings cut it into slides, so they keep the level the author wrote and
// take no part in the book's anchor and numbering scheme.
func TestFlattenSlideHeadingsAreUntouched(t *testing.T) {
	res := flattenTestBook(t)

	if !containsHeading(res.Slides, "# ", "Erster Abschnitt") {
		t.Errorf("a slide heading was shifted:\n%s", res.Slides)
	}
	if strings.Contains(res.Slides, "{#bm-") {
		t.Errorf("the deck carries book anchors:\n%s", res.Slides)
	}
	if strings.Contains(res.Slides, ".unnumbered") {
		t.Errorf("the deck carries book numbering attributes:\n%s", res.Slides)
	}
}

// TestFlattenSlidesKeepAudienceWrapping checks that a deck is still built per
// agency: slides taken out of an `_FW` folder keep the marker the content
// filter selects them by.
func TestFlattenSlidesKeepAudienceWrapping(t *testing.T) {
	res := flattenTestBook(t)

	if !opensDivOfClass(res.Slides, "fw") {
		t.Errorf("the _FW folder's slides lost their wrapper:\n%s", res.Slides)
	}
}

// TestFlattenWithoutExtractSlides covers the other setting: the slide divs
// stay in the book and no deck is produced.
func TestFlattenWithoutExtractSlides(t *testing.T) {
	root := loadTestTree(t)
	res, err := Flatten(root, Options{ProjectRoot: testProject})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(res.Content, "::: slide") {
		t.Errorf("slide divs were dropped from the book:\n%s", res.Content)
	}
	if res.Slides != "" || res.SlideBlocks != 0 {
		t.Errorf("a deck was produced anyway: %d blocks\n%s", res.SlideBlocks, res.Slides)
	}
}

// TestFlattenWithoutSlideBlocks checks that a book that has no slides
// produces no deck at all rather than an empty document.
func TestFlattenWithoutSlideBlocks(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir+"/_quarto.yml", "project:\n  type: website\n")
	writeFile(t, dir+"/book/index.qmd", "---\ntitle: B\n---\n\n::: explanation\n# B\n:::\n")

	root, err := LoadTree(dir+"/book", dir, quarto)
	if err != nil {
		t.Fatal(err)
	}
	res, err := Flatten(root, Options{ProjectRoot: dir, ExtractSlides: true})
	if err != nil {
		t.Fatal(err)
	}
	if res.Slides != "" {
		t.Errorf("Slides = %q, want empty", res.Slides)
	}
}

func TestFlattenHeadingLevels(t *testing.T) {
	res := flattenTestBook(t)

	// Each tree level has a meaning in print (issue #96): the topic's
	// index is the book's preliminaries, the level below holds sections,
	// the next chapters, and only what lies deeper is demoted.
	tests := []struct{ heading, want string }{
		// The book root's index keeps its own levels.
		{"Test Book", "# "},
		// A section's headings stay as written.
		{"Erster Abschnitt", "# "},
		// So do a chapter's.
		{"Alpha-Seite", "# "},
		{"Unterpunkt", "## "},
		{"Beta-Seite", "## "},
		// One level below a chapter, headings go down one level: the
		// page writes `##`.
		{"Tiefe Seite", "### "},
		// A page whose title lives only in the front matter gets a
		// generated heading; its own sections stay below it.
		{"Zweiter Abschnitt", "# "},
		{"Ein Unterpunkt", "## "},
	}

	for _, tc := range tests {
		if !containsHeading(res.Content, tc.want, tc.heading) {
			t.Errorf("expected %q at level %q:\n%s", tc.heading, strings.TrimSpace(tc.want), res.Content)
		}
	}
}

// A section's own page goes into a folio-section div, which the renderers
// style from _brand.yml's meta.fonts.section; its children stay outside.
func TestFlattenWrapsSections(t *testing.T) {
	res := flattenTestBook(t)
	want := ":::: " + SectionClass + "\n::: explanation\n# Erster Abschnitt {#bm-book-erster}\n\n" +
		"Einleitung zum ersten Abschnitt.\n:::\n::::\n\n::: explanation\n# Alpha-Seite"
	if !strings.Contains(res.Content, want) {
		t.Errorf("section not wrapped on its own:\n%s", res.Content)
	}
}

// The contents go after the preliminaries: the flattened book marks the
// place right after the topic's index page.
func TestFlattenMarksTheContents(t *testing.T) {
	res := flattenTestBook(t)
	i := strings.Index(res.Content, "::: "+TOCClass+"\n:::")
	if i < 0 {
		t.Fatalf("no contents marker:\n%s", res.Content)
	}
	if j := strings.Index(res.Content, "Willkommen."); j < 0 || j > i {
		t.Errorf("the preliminaries do not come before the contents marker")
	}
	if j := strings.Index(res.Content, "Erster Abschnitt"); j < i {
		t.Errorf("the first section comes before the contents marker")
	}
}

// With prefixes, sections are titled "Part n" and chapters "Chapter n",
// numbered through the book.
func TestFlattenPrefixes(t *testing.T) {
	root := loadTestTree(t)
	res, err := Flatten(root, Options{ProjectRoot: testProject, WrapAudience: true, ExtractSlides: true,
		SectionPrefix: "Teil", ChapterPrefix: "Kapitel"})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`# Teil 1: Erster Abschnitt {#bm-book-erster folio-prefix="Teil 1: "}`,
		`# Kapitel 1: Alpha-Seite {#bm-book-erster-alpha folio-prefix="Kapitel 1: "}`,
		`## Kapitel 2: Beta-Seite {#bm-book-erster-beta folio-prefix="Kapitel 2: "}`,
		"# Teil 2: Zweiter Abschnitt",
		"## Kapitel 3: Ein Unterpunkt",
		"# Teil 3: Nur Feuerwehr",
		"## Kapitel 4: Feuerwehr-Detailseite",
	} {
		if !strings.Contains(res.Content, want) {
			t.Errorf("missing %q:\n%s", want, res.Content)
		}
	}
	if strings.Contains(res.Content, "Kapitel 1: Tiefe") || strings.Contains(res.Content, "Teil 1: Test Book") {
		t.Errorf("a prefix went to a page that is neither section nor chapter:\n%s", res.Content)
	}
}

// With chapters per part, a chapter is numbered within its section, after
// the section's number, whether or not sections have a prefix (issue #207).
func TestFlattenPrefixesPerPart(t *testing.T) {
	root := loadTestTree(t)
	res, err := Flatten(root, Options{ProjectRoot: testProject, WrapAudience: true, ExtractSlides: true,
		ChapterPrefix: "Kapitel", ChaptersPerPart: true})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`# Kapitel 1.1: Alpha-Seite {#bm-book-erster-alpha folio-prefix="Kapitel 1.1: "}`,
		`## Kapitel 1.2: Beta-Seite`,
		"## Kapitel 2.1: Ein Unterpunkt",
		"## Kapitel 3.1: Feuerwehr-Detailseite",
	} {
		if !strings.Contains(res.Content, want) {
			t.Errorf("missing %q:\n%s", want, res.Content)
		}
	}
	if strings.Contains(res.Content, "Teil ") {
		t.Errorf("a section got a prefix:\n%s", res.Content)
	}
}

// The headings below a section's title are its chapters and get their
// prefixes before those of the section's pages, the same one where sibling
// content divs repeat a heading; an unnumbered heading gets none (issue #246).
func TestFlattenPrefixesInSections(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir+"/book/index.md", "# B\n")
	writeFile(t, dir+"/book/part1/index.md", "# Part 1\n\n::: explanation\n## Inline\n\n### Detail\n:::\n\n"+
		"::: tutorial\n## Inline\n:::\n\n## Notes {-}\n\n::: slide\n## Slide\n:::\n\n::: {.callout-tip}\n## Tip\n:::\n\n"+
		"::: {.content-visible when-format=\"html\"}\n## Web only\n:::\n")
	writeFile(t, dir+"/book/part1/chapter1/index.md", "# Chapter\n")
	root, err := LoadTree(dir+"/book", dir, quarto)
	if err != nil {
		t.Fatal(err)
	}
	res, err := Flatten(root, Options{ProjectRoot: dir, ChapterPrefix: "Kapitel", ChaptersPerPart: true})
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(res.Content, `## Kapitel 1.1: Inline {folio-prefix="Kapitel 1.1: "}`); n != 2 {
		t.Errorf("the inline chapter has its prefix %d times, want 2:\n%s", n, res.Content)
	}
	// Headings the document leaves out or makes something else count for
	// nothing, as for the numbers (issue #189).
	for _, want := range []string{"\n### Detail\n", "\n## Notes {-}\n", "\n## Slide\n", "\n## Tip\n", "\n## Web only\n", "# Kapitel 1.2: Chapter"} {
		if !strings.Contains(res.Content, want) {
			t.Errorf("missing %q:\n%s", want, res.Content)
		}
	}
}

// With page markers, each page's content starts with a div that names the
// page, and its id if the front matter gives one.
func TestFlattenPageMarkers(t *testing.T) {
	root := loadTestTree(t)
	res, err := Flatten(root, Options{ProjectRoot: testProject, PageMarkers: true})
	if err != nil {
		t.Fatal(err)
	}
	want := "::: {.folio-page page=\"book/erster/alpha\"}\n:::\n\n::: explanation\n# Alpha-Seite"
	if !strings.Contains(res.Content, want) {
		t.Errorf("missing %q:\n%s", want, res.Content)
	}
	if res, _ := Flatten(loadTestTree(t), Options{ProjectRoot: testProject}); strings.Contains(res.Content, "folio-page") {
		t.Errorf("page markers without the option")
	}
}

// Demoting below h6 sets the heading as emphasized text, in place of the
// h7, h8 and h9 Markdown does not have, and says so.
func TestFlattenMocksHeadingsBeyondSix(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir+"/book/index.md", "# B\n")
	deep := dir + "/book/s/c/d1/d2/d3"
	writeFile(t, dir+"/book/s/index.md", "# S\n")
	writeFile(t, dir+"/book/s/c/index.md", "# C\n")
	writeFile(t, dir+"/book/s/c/d1/index.md", "# D1\n")
	writeFile(t, dir+"/book/s/c/d1/d2/index.md", "# D2\n")
	writeFile(t, deep+"/index.md", "# D3\n\n#### Four\n\n##### Five\n\n###### Six\n")

	root, err := LoadTree(dir+"/book", dir, quarto)
	if err != nil {
		t.Fatal(err)
	}
	res, err := Flatten(root, Options{ProjectRoot: dir})
	if err != nil {
		t.Fatal(err)
	}
	// d3 is three levels below its chapter: `#` becomes `####`.
	for _, want := range []string{"#### D3 {#", "\n**Four**\n", "\n***Five***\n", "\n*Six*\n"} {
		if !strings.Contains(res.Content, want) {
			t.Errorf("missing %q:\n%s", want, res.Content)
		}
	}
	if len(res.Warnings) != 3 || !strings.Contains(strings.Join(res.Warnings, "\n"), "level 7,") {
		t.Errorf("warnings = %v, want one per heading beyond level 6", res.Warnings)
	}
}

func TestFlattenAudienceWrapping(t *testing.T) {
	res := flattenTestBook(t)

	if !strings.Contains(res.Content, ":::: fw\n") {
		t.Error("the _FW folder was not wrapped in a fw div")
	}
	// A page nested inside an already-wrapped folder must not be wrapped
	// a second time.
	if strings.Count(res.Content, " fw\n") != 1 {
		t.Errorf("expected exactly one fw wrapper, content:\n%s", res.Content)
	}

	root := loadTestTree(t)
	plain, err := Flatten(root, Options{ProjectRoot: testProject})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(plain.Content, ":::: fw") {
		t.Error("WrapAudience=false still produced a wrapper")
	}
}

func TestFlattenLinkRewriting(t *testing.T) {
	res := flattenTestBook(t)

	if !strings.Contains(res.Content, "[Alpha](#bm-book-erster-alpha)") {
		t.Error("in-book link was not rewritten")
	}
	if !strings.Contains(res.Content, "[Extern](/anderes/kapitel/)") {
		t.Error("link leaving the book must not be rewritten")
	}
	if !strings.Contains(res.Content, "![Bord](/assets/images/bord.png)") {
		t.Error("media path must survive untouched")
	}

	root := loadTestTree(t)
	plain, err := Flatten(root, Options{ProjectRoot: testProject})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(plain.Content, "[Alpha](/book/erster/alpha/)") {
		t.Error("RewriteLinks=false still rewrote the link")
	}
}

func TestFlattenAnchorsAreUnique(t *testing.T) {
	root := loadTestTree(t)
	res, err := Flatten(root, Options{ProjectRoot: testProject, RewriteLinks: true, WrapAudience: true})
	if err != nil {
		t.Fatal(err)
	}

	seen := map[string]bool{}
	root.Walk(func(n *Node) {
		if n.Anchor == "" {
			t.Errorf("%s: no anchor assigned", n.Rel)
			return
		}
		if seen[n.Anchor] {
			t.Errorf("%s: anchor %q is not unique", n.Rel, n.Anchor)
		}
		seen[n.Anchor] = true
		if !hasAnchor(res.Content, n.Anchor) {
			t.Errorf("%s: anchor %q missing from the output", n.Rel, n.Anchor)
		}
	})
}

func TestFlattenRepairsUnbalancedPage(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir+"/_quarto.yml", "project:\n  type: website\n")
	writeFile(t, dir+"/book/index.qmd", "---\ntitle: B\norder: 1\n---\n\n# B\n")
	// This page forgets to close both a code fence and a div.
	writeFile(t, dir+"/book/kaputt/index.qmd", "---\norder: 1\n---\n\n::: explanation\n## Kaputt\n\n```sql\nSELECT 1\n")
	writeFile(t, dir+"/book/danach/index.qmd", "---\norder: 2\n---\n\n::: explanation\n## Danach\n:::\n")

	root, err := LoadTree(dir+"/book", dir, quarto)
	if err != nil {
		t.Fatal(err)
	}
	res, err := Flatten(root, Options{ProjectRoot: dir})
	if err != nil {
		t.Fatal(err)
	}

	if len(res.Warnings) != 1 || !strings.Contains(res.Warnings[0], "unbalanced markup repaired") {
		t.Fatalf("warnings = %v", res.Warnings)
	}
	// The following chapter must still be a heading, not code or div content.
	if !containsHeading(res.Content, "## ", "Danach") {
		t.Errorf("the next page was swallowed:\n%s", res.Content)
	}
	if !balanced(res.Content) {
		t.Errorf("output is not balanced:\n%s", res.Content)
	}
}

func TestFlattenDirectoryWithoutIndex(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir+"/_quarto.yml", "project:\n  type: website\n")
	writeFile(t, dir+"/book/index.qmd", "---\ntitle: B\n---\n\n# B\n")
	writeFile(t, dir+"/book/ohne-index/seite.qmd", "---\norder: 1\n---\n\n## Seite\n")

	root, err := LoadTree(dir+"/book", dir, quarto)
	if err != nil {
		t.Fatal(err)
	}
	res, err := Flatten(root, Options{ProjectRoot: dir})
	if err != nil {
		t.Fatal(err)
	}

	if len(res.Warnings) != 1 || !strings.Contains(res.Warnings[0], "no index.qmd") {
		t.Fatalf("warnings = %v", res.Warnings)
	}
	// The folder still contributes a heading so its child stays nested.
	if !containsHeading(res.Content, "# ", "Ohne index") {
		t.Errorf("missing generated folder heading:\n%s", res.Content)
	}
	if !containsHeading(res.Content, "## ", "Seite") {
		t.Errorf("child page is at the wrong level:\n%s", res.Content)
	}
}

func TestFlattenPageWithoutHeadingOrTitle(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir+"/_quarto.yml", "project:\n  type: website\n")
	writeFile(t, dir+"/book/index.qmd", "---\ntitle: B\n---\n\n# B\n")
	// A page made of nothing but a slide: the chapter it stands for is
	// still needed in the book, and neither a heading nor a title says
	// what to call it, so the folder name does.
	writeFile(t, dir+"/book/nur-folien/index.qmd", "---\norder: 1\n---\n\n::: slide\n- x\n:::\n")

	root, err := LoadTree(dir+"/book", dir, quarto)
	if err != nil {
		t.Fatal(err)
	}
	for _, extract := range []bool{false, true} {
		res, err := Flatten(root, Options{ProjectRoot: dir, ExtractSlides: extract})
		if err != nil {
			t.Fatal(err)
		}
		if !containsHeading(res.Content, "# ", "Nur folien") {
			t.Errorf("ExtractSlides=%v: expected a generated heading:\n%s", extract, res.Content)
		}
	}
}

func TestNormaliseTitle(t *testing.T) {
	tests := []struct{ in, want string }{
		{"Die  Wartenwand", "die wartenwand"},
		{"**Fett**", "fett"},
		{`„Zitat"`, "zitat"},
		{"", ""},
	}
	for _, tc := range tests {
		if got := normaliseTitle(tc.in); got != tc.want {
			t.Errorf("normaliseTitle(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestWrapInDiv(t *testing.T) {
	got := wrapInDiv("::: a\n:::::: b\n::::::\n:::", "fw")
	want := "::::::: fw\n::: a\n:::::: b\n::::::\n:::\n:::::::"
	if got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestTrimBlankEdges(t *testing.T) {
	got := trimBlankEdges([]string{"", "  ", "a", "", "b", "", ""})
	want := []string{"a", "", "b"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestAbsoluteIncludes(t *testing.T) {
	for _, tc := range []struct {
		name string
		line string
		want string
	}{
		{"absolute", "{{< include /assets/templates/kolophon.md >}}", "{{< include /assets/templates/kolophon.md >}}"},
		{"absolute quoted", `{{< include "/assets/a b.md" >}}`, `{{< include "/assets/a b.md" >}}`},
		{"relative", "{{< include ../shared/x.md >}}", "{{< include /book/shared/x.md >}}"},
		{"relative quoted", `  {{< include 'x.md' >}}`, `  {{< include '/book/ch/x.md' >}}`},
		{"not the whole line", "text {{< include b.md >}}", "text {{< include b.md >}}"},
		{"escaped", "{{{< include b.md >}}}", "{{{< include b.md >}}}"},
		{"other shortcode", "{{< pagebreak >}}", "{{< pagebreak >}}"},
	} {
		got := absoluteIncludes([]string{tc.line}, "book/ch")
		if got[0] != tc.want {
			t.Errorf("%s: absoluteIncludes(%q) = %q, want %q", tc.name, tc.line, got[0], tc.want)
		}
	}
	got := absoluteIncludes([]string{"```", "{{< include x.md >}}", "```"}, "book")
	if got[1] != "{{< include x.md >}}" {
		t.Errorf("an include in a code fence was rewritten: %q", got[1])
	}
}

func TestFlattenTitleWithIncludedHeading(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir+"/book/index.qmd", "---\ntitle: B\n---\n\n# B\n")
	writeFile(t, dir+"/book/kolophon.qmd", "---\norder: 1\n---\n\n{{< include /assets/a.md >}}\n")
	writeFile(t, dir+"/book/plain.qmd", "---\norder: 2\n---\n\n{{< include /assets/plain.md >}}\n")
	writeFile(t, dir+"/book/loop.qmd", "---\norder: 3\n---\n\n{{< include /assets/loop.md >}}\n")
	writeFile(t, dir+"/assets/a.md", "---\norder: 9999\n---\n\n{{< include b.md >}}\n")
	writeFile(t, dir+"/assets/b.md", "```\n# not a heading\n```\n\n# Rechtliche Hinweise\n")
	writeFile(t, dir+"/assets/plain.md", "Just text.\n\n```\n# code\n```\n")
	writeFile(t, dir+"/assets/loop.md", "{{< include /assets/loop.md >}}\n")

	root, err := LoadTree(dir+"/book", dir, quarto)
	if err != nil {
		t.Fatal(err)
	}
	res, err := Flatten(root, Options{ProjectRoot: dir})
	if err != nil {
		t.Fatal(err)
	}
	if containsHeading(res.Content, "#", " Kolophon") {
		t.Errorf("a title was generated although the include brings a heading:\n%s", res.Content)
	}
	for _, name := range []string{"Plain", "Loop"} {
		if !containsHeading(res.Content, "# ", name) {
			t.Errorf("missing generated heading %q:\n%s", name, res.Content)
		}
	}
}

func TestFlattenRelativeInclude(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir+"/book/index.qmd", "---\ntitle: B\n---\n\n# B\n")
	writeFile(t, dir+"/book/absolut/index.qmd", "---\norder: 1\n---\n\n# Absolut\n\n{{< include /assets/templates/kolophon.md >}}\n")
	writeFile(t, dir+"/book/relativ/index.qmd", "---\norder: 2\n---\n\n# Relativ\n\n{{< include ../kolophon.md >}}\n")

	root, err := LoadTree(dir+"/book", dir, quarto)
	if err != nil {
		t.Fatal(err)
	}
	res, err := Flatten(root, Options{ProjectRoot: dir})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Warnings) != 0 {
		t.Errorf("warnings = %v, want none", res.Warnings)
	}
	for _, want := range []string{"{{< include /assets/templates/kolophon.md >}}", "{{< include /book/kolophon.md >}}"} {
		if !strings.Contains(res.Content, want) {
			t.Errorf("flattened book lacks %q:\n%s", want, res.Content)
		}
	}
}

// A volume of a bundle has its index page, the title and the
// preliminaries, in a folio-volume div, and leaves the contents to the
// bundle (issue #273).
func TestFlattenVolume(t *testing.T) {
	root := loadTestTree(t)
	res, err := Flatten(root, Options{ProjectRoot: testProject, Volume: true})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(res.Content, TOCClass) {
		t.Errorf("a volume marks the contents:\n%s", firstLines(res.Content, 20))
	}
	fence, class, _ := strings.Cut(firstLines(res.Content, 1), " ")
	if strings.Trim(fence, ":") != "" || class != VolumeClass {
		t.Fatalf("volume does not open with its div:\n%s", firstLines(res.Content, 20))
	}
	end := strings.Index(res.Content, "\n"+fence+"\n")
	if i := strings.Index(res.Content, "Willkommen."); i < 0 || i > end {
		t.Errorf("the preliminaries are not in the volume's div:\n%s", firstLines(res.Content, 20))
	}
	if i := strings.Index(res.Content, "Erster Abschnitt"); i < end {
		t.Errorf("the first section is in the volume's div")
	}
}
