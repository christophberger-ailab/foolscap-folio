package docx

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	dx "github.com/mmonterroca/docxgo/v2"
	"github.com/mmonterroca/docxgo/v2/domain"

	"github.com/christophberger-ailab/foolscap-folio/internal/markdown"
	"github.com/christophberger-ailab/foolscap-folio/internal/svgimage"
)

// build writes Markdown to a DOCX and returns its parts by name. Every XML
// part must be well-formed.
func build(t *testing.T, md string, o Options) map[string]string {
	t.Helper()
	d := markdown.Parse([]byte(md))
	d.Prepare(markdown.Options{})
	path := filepath.Join(t.TempDir(), "out.docx")
	if err := Write(path, d, o); err != nil {
		t.Fatal(err)
	}
	return readParts(t, path)
}

func readParts(t *testing.T, path string) map[string]string {
	t.Helper()
	zr, err := zip.OpenReader(path)
	if err != nil {
		t.Fatal(err)
	}
	defer zr.Close()
	parts := map[string]string{}
	for _, f := range zr.File {
		r, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		b, err := io.ReadAll(r)
		r.Close()
		if err != nil {
			t.Fatal(err)
		}
		parts[f.Name] = string(b)
		if strings.HasSuffix(f.Name, ".xml") || strings.HasSuffix(f.Name, ".rels") {
			dec := xml.NewDecoder(bytes.NewReader(b))
			for {
				if _, err := dec.Token(); err != nil {
					if err != io.EOF {
						t.Errorf("%s is not well-formed: %v", f.Name, err)
					}
					break
				}
			}
		}
	}
	return parts
}

func has(t *testing.T, s string, subs ...string) {
	t.Helper()
	for _, sub := range subs {
		if !strings.Contains(s, sub) {
			t.Errorf("missing %q in\n%s", sub, abbreviate(s))
		}
	}
}

func lacks(t *testing.T, s string, subs ...string) {
	t.Helper()
	for _, sub := range subs {
		if strings.Contains(s, sub) {
			t.Errorf("unexpected %q in\n%s", sub, abbreviate(s))
		}
	}
}

func abbreviate(s string) string {
	if len(s) > 6000 {
		return s[:6000] + "..."
	}
	return s
}

func writePNG(t *testing.T, path string, w, h int) {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for x := 0; x < w; x++ {
		for y := 0; y < h; y++ {
			img.Set(x, y, color.RGBA{R: 200, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestPackage(t *testing.T) {
	p := build(t, "Hello\n", Options{Title: "My Title", Lang: "de-DE"})
	for _, name := range []string{"[Content_Types].xml", "word/document.xml", "word/styles.xml", "docProps/core.xml"} {
		if _, ok := p[name]; !ok {
			t.Errorf("part %s missing", name)
		}
	}
	has(t, p["docProps/core.xml"], "<dc:title>My Title</dc:title>")
	has(t, p["word/styles.xml"], `w:lang w:val="de-DE"`)
	has(t, p["word/document.xml"], `w:pgSz w:w="11906" w:h="16838"`, "<w:t xml:space=\"preserve\">Hello</w:t>")
}

func TestHeadingsAndLinks(t *testing.T) {
	p := build(t, `# Intro {#intro}

## Second Part

See [below](#second-part), [the site](https://example.com/x?a=1&b=2), <https://auto.example.org> and [again](https://example.com/x?a=1&b=2).
`, Options{})
	doc := p["word/document.xml"]
	has(t, doc, `<w:pStyle w:val="Heading1"/>`, `<w:pStyle w:val="Heading2"/>`,
		`w:name="intro"`, `w:name="second-part"`,
		`<w:hyperlink w:anchor="second-part" w:history="1">`)
	// bookmark starts and ends pair up
	if a, b := strings.Count(doc, "<w:bookmarkStart"), strings.Count(doc, "<w:bookmarkEnd"); a != 2 || a != b {
		t.Errorf("bookmarks: %d starts, %d ends", a, b)
	}
	rels := p["word/_rels/document.xml.rels"]
	has(t, rels, `Target="https://example.com/x?a=1&amp;b=2" TargetMode="External"`, `Target="https://auto.example.org"`)
	if n := strings.Count(rels, "example.com/x"); n != 1 {
		t.Errorf("the same URL got %d relationships", n)
	}
	if n := len(regexp.MustCompile(`<w:hyperlink r:id="rIdQm\d+"`).FindAllString(doc, -1)); n != 3 {
		t.Errorf("%d external hyperlinks, want 3", n)
	}
	has(t, doc, `<w:rStyle w:val="Hyperlink"/>`)
}

func TestInlineFormatting(t *testing.T) {
	p := build(t, "A *it* **bold** ~~gone~~ `mono` end\\\nnext line  \nsecond<br>third &amp; \\* ok\n", Options{})
	doc := p["word/document.xml"]
	has(t, doc, `<w:i/>`, `<w:b/>`, `<w:strike/>`, `<w:rStyle w:val="VerbatimChar"/>`,
		`>mono</w:t>`, `third &amp; * ok`)
	if n := strings.Count(doc, "<w:br/>"); n != 3 {
		t.Errorf("%d line breaks, want 3", n)
	}
	has(t, p["word/styles.xml"], `w:styleId="VerbatimChar"`)
	lacks(t, doc, "&amp;amp;")
}

func TestLists(t *testing.T) {
	p := build(t, `- one
  - nested
- two

3. three
4. four

Text between.

1. first
2. second

   continued paragraph
`, Options{})
	doc := p["word/document.xml"]
	num := p["word/numbering.xml"]
	has(t, doc, `<w:ilvl w:val="1"/>`)
	has(t, num, `w:numFmt w:val="bullet"`, `w:numFmt w:val="decimal"`)
	has(t, p["word/_rels/document.xml.rels"], "numbering.xml")
	has(t, p["[Content_Types].xml"], "/word/numbering.xml")
	// two ordered lists: two instances, one starting at 3, one at 1
	has(t, num, `<w:startOverride w:val="3"/>`)
	if n := strings.Count(num, `<w:num w:numId=`); n != 3 { // bullets + 2 ordered
		t.Errorf("%d num instances, want 3", n)
	}
	ids := regexp.MustCompile(`<w:numId w:val="(\d+)"/>`).FindAllStringSubmatch(doc, -1)
	seen := map[string]bool{}
	for _, m := range ids {
		seen[m[1]] = true
	}
	if len(seen) != 3 {
		t.Errorf("document uses numIds %v, want 3 distinct", seen)
	}
	has(t, doc, "continued paragraph")
}

func TestBlockQuoteAndCode(t *testing.T) {
	p := build(t, "> quoted\n\n```go\nline1\n\n\tindented\n```\n\n    indented code block\n", Options{})
	doc := p["word/document.xml"]
	has(t, doc, `<w:pStyle w:val="Quote"/>`, `<w:pStyle w:val="SourceCode"/>`,
		`>line1</w:t>`, `<w:tab/>`, `>indented</w:t>`, `indented code block`)
	if n := strings.Count(doc, `<w:pStyle w:val="SourceCode"/>`); n != 2 {
		t.Errorf("%d code paragraphs, want 2", n)
	}
	has(t, p["word/styles.xml"], `w:styleId="SourceCode"`, "Consolas")
}

func TestTable(t *testing.T) {
	p := build(t, "| Left | Mid | Right |\n|:--|:-:|--:|\n| a | **b** | c |\n| d | e | f |\n", Options{})
	doc := p["word/document.xml"]
	has(t, doc, "<w:tbl>", "<w:tblHeader/>", `<w:tblBorders>`, `<w:jc w:val="center"/>`, `<w:jc w:val="right"/>`)
	if n := strings.Count(doc, "<w:tr>"); n != 3 {
		t.Errorf("%d rows, want 3", n)
	}
	if n := strings.Count(doc, "<w:gridCol "); n != 3 {
		t.Errorf("%d grid columns, want 3", n)
	}
	// header cells are bold, body cell "a" is not
	has(t, doc, `<w:b/></w:rPr><w:t xml:space="preserve">Left`)
	has(t, doc, `<w:r><w:t xml:space="preserve">a</w:t>`)
}

func TestThematicBreakAndPageBreak(t *testing.T) {
	p := build(t, "one\n\n---\n\n::: {.pagebreak}\n:::\n\ntwo\n", Options{})
	doc := p["word/document.xml"]
	has(t, doc, `<w:pBdr><w:bottom w:val="single"`, `<w:br w:type="page"/>`)
}

func TestDefinitionsDivsSpans(t *testing.T) {
	p := build(t, "Term\n: The *definition*\n\n::: {.custom #box}\nInside [span]{.x #sp} text\n:::\n\n[x](#box) [y](#sp)\n", Options{})
	doc := p["word/document.xml"]
	has(t, doc, `<w:keepNext/>`, `<w:b/>`, `<w:ind w:left="720"/>`, "Inside ", "span", "text",
		`w:name="box"`, `w:name="sp"`, `<w:hyperlink w:anchor="box"`, `<w:hyperlink w:anchor="sp"`)
	if a, b := strings.Count(doc, "<w:bookmarkStart"), strings.Count(doc, "<w:bookmarkEnd"); a != b {
		t.Errorf("%d bookmark starts, %d ends", a, b)
	}
}

func TestFootnotes(t *testing.T) {
	p := build(t, "Text[^a] and more[^b].\n\n[^a]: First note with [a link](https://example.org).\n[^b]: Second.\n", Options{})
	doc := p["word/document.xml"]
	fn := p["word/footnotes.xml"]
	if n := strings.Count(doc, "<w:footnoteReference "); n != 2 {
		t.Errorf("%d footnote references, want 2", n)
	}
	has(t, doc, `<w:footnoteReference w:id="1"/>`, `<w:footnoteReference w:id="2"/>`, `w:val="FootnoteReference"`)
	has(t, fn, `w:type="separator"`, `w:type="continuationSeparator"`, `<w:footnote w:id="1">`, `<w:footnote w:id="2">`,
		"<w:footnoteRef/>", "First note with ", "Second.", "HYPERLINK")
	has(t, p["word/_rels/document.xml.rels"], "/footnotes")
	has(t, p["[Content_Types].xml"], "/word/footnotes.xml")
	has(t, p["word/settings.xml"], "<w:footnotePr>")
	lacks(t, doc, "[^a]")
}

func TestCallouts(t *testing.T) {
	p := build(t, `::: {.callout-warning}
## Careful
Body with **bold**.
:::

::: callout
Plain without title.
:::

::: {.callout-tip title="Own title"}
Tip body.
:::
`, Options{Lang: "de"})
	doc := p["word/document.xml"]
	if n := strings.Count(doc, "<w:tbl>"); n != 3 {
		t.Fatalf("%d tables, want 3", n)
	}
	// title row shaded in a tint of the colour, thick left border in the colour
	has(t, doc, `w:color="FFC107"`, `w:color="6C757D"`, `w:color="198754"`, `w:sz="24"`, `w:fill="FFF6DA"`,
		"Careful", "Own title", "Plain without title.")
	// the plain callout has only a body row: 2 + 1 + 2 rows
	if n := strings.Count(doc, "<w:tr>") + strings.Count(doc, "<w:tr "); n != 5 {
		t.Errorf("%d rows, want 5", n)
	}
	lacks(t, doc, "<w:pStyle w:val=\"Heading2\"/>")
}

func TestCalloutDefaultTitleGerman(t *testing.T) {
	d := markdown.Parse([]byte("::: callout-note\nText\n:::\n"))
	d.Prepare(markdown.Options{Lang: "de"})
	path := filepath.Join(t.TempDir(), "o.docx")
	if err := Write(path, d, Options{Lang: "de"}); err != nil {
		t.Fatal(err)
	}
	has(t, readParts(t, path)["word/document.xml"], "Hinweis", `w:color="0D6EFD"`)
}

func TestImages(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "img"), 0o755); err != nil {
		t.Fatal(err)
	}
	writePNG(t, filepath.Join(root, "img", "a.png"), 200, 100)
	writePNG(t, filepath.Join(root, "big.png"), 3000, 1500)
	writePNG(t, filepath.Join(root, "tall.png"), 1000, 4000)
	os.WriteFile(filepath.Join(root, "logo.svg"), []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="40" height="20"><rect width="40" height="20" fill="blue"/></svg>`), 0o644)
	p := build(t, `![natural](img/a.png)

![rooted](/img/a.png){width=50%}

![abs](img/a.png){width=8cm}

![px](img/a.png){width=300px}

![inch](img/a.png){width=3in}

![big](big.png)

![vector](logo.svg)

Inline ![small](img/a.png){height=1cm} picture.

![styled](img/a.png){style="width: 4cm; height: 1cm"}

![em](img/a.png){width=10em}

![quarter height](tall.png){height=25%}

![tall](tall.png)

![tall and wide](img/a.png){width=10cm height=40cm}
`, Options{Root: root})
	doc := p["word/document.xml"]
	exts := regexp.MustCompile(`<wp:extent cx="(\d+)" cy="(\d+)"/>`).FindAllStringSubmatch(doc, -1)
	if len(exts) != 13 {
		t.Fatalf("%d pictures, want 13:\n%s", len(exts), abbreviate(doc))
	}
	full := 9072 * 635                   // A4 with 2.5 cm margins, in EMU
	tall := (16838 - 2*1417 - 400) * 635 // its text height, less room for a caption
	want := [][2]int{
		{200 * 9525, 100 * 9525},
		{full / 2, full / 4},
		{8 * 360000, 4 * 360000},
		{300 * 9525, 150 * 9525},
		{3 * 914400, 3 * 914400 / 2},
		{full, full / 2},          // capped at the text width
		{40 * 9525, 20 * 9525},    // an SVG, at its natural size
		{720000, 360000},          // height=1cm keeps the aspect ratio
		{4 * 360000, 360000},      // the style's width and height (issue #147)
		{110 * 12700, 55 * 12700}, // 10em of the 11 pt body text
		{tall / 16, tall / 4},     // a percentage of the height is one of the text height (issue #149)
		{tall / 4, tall},          // shrunk to fit the page's height
		{tall / 4, tall},          // both given, shrunk to fit, keeping their ratio
	}
	for i, w := range want {
		var cx, cy int
		fmt.Sscan(exts[i][1], &cx)
		fmt.Sscan(exts[i][2], &cy)
		if abs(cx-w[0]) > 1 || abs(cy-w[1]) > 1 {
			t.Errorf("picture %d is %d x %d EMU, want %d x %d", i+1, cx, cy, w[0], w[1])
		}
	}
	has(t, doc, `r:embed="rIdQmImg1"`, `descr="natural"`, `descr="vector"`, `<w:jc w:val="center"/>`)
	has(t, p["word/_rels/document.xml.rels"], `Target="media/folio-image1.png"`)
	has(t, p["[Content_Types].xml"], `Extension="png"`)
	if _, ok := p["word/media/folio-image1.png"]; !ok {
		t.Error("media file missing")
	}
	if !strings.HasPrefix(p["word/media/folio-image1.png"], "\x89PNG") {
		t.Error("media file is not the PNG")
	}
}

// An image keeps to its max-width and max-height (issue #219), and to the
// room its callout, table cell or list item leaves (issue #220).
func TestImageFitsItsBox(t *testing.T) {
	root := t.TempDir()
	writePNG(t, filepath.Join(root, "a.png"), 200, 100)
	writePNG(t, filepath.Join(root, "big.png"), 3000, 1500)
	p := build(t, `![m](big.png){max-width=5cm}

![h](big.png){style="max-height: 1cm"}

![s](a.png){max-width=10cm}

![p](big.png){width=12cm max-width=50%}

::: callout-note
![c](big.png)
:::

| A | B |
|---|---|
| ![t](big.png) | b |

- ![l](big.png)

> ![q](big.png)
`, Options{Root: root})
	doc := p["word/document.xml"]
	exts := regexp.MustCompile(`<wp:extent cx="(\d+)" cy="(\d+)"/>`).FindAllStringSubmatch(doc, -1)
	if len(exts) != 8 {
		t.Fatalf("%d pictures, want 8:\n%s", len(exts), abbreviate(doc))
	}
	full := 9072 // A4 with 2.5 cm margins, in twips
	want := []int{
		5 * 360000,
		2 * 360000,
		200 * 9525,
		full / 2 * 635,
		(full - 2*160 - 60) * 635, // the callout's cell margins and its left border
		(full/2 - 2*100) * 635,    // a column's width, less the cell margins
		(full - 720) * 635,        // the list item's indent
		(full - 2*567) * 635,      // the quote's indents
	}
	for i, w := range want {
		var cx, cy int
		fmt.Sscan(exts[i][1], &cx)
		fmt.Sscan(exts[i][2], &cy)
		if abs(cx-w) > 1 || abs(cx-2*cy) > 2 && i != 2 {
			t.Errorf("picture %d is %d x %d EMU, want %d wide, half as high", i+1, cx, cy, w)
		}
	}
}

func abs(i int) int {
	if i < 0 {
		return -i
	}
	return i
}

// A missing image does not stop the render: the project's placeholder
// stands in for it, and the warning names the image.
func TestMissingImage(t *testing.T) {
	root := t.TempDir()
	ph := filepath.Join(root, "assets", "static", "_placeholder.svg")
	os.MkdirAll(filepath.Dir(ph), 0o755)
	os.WriteFile(ph, []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="64" height="32"><rect width="64" height="32" fill="red"/></svg>`), 0o644)
	var warned []string
	p := build(t, "![x](nope.png)\n", Options{Root: root, Warn: func(f string, a ...any) {
		warned = append(warned, fmt.Sprintf(f, a...))
	}})
	has(t, p["word/document.xml"], fmt.Sprintf(`<wp:extent cx="%d" cy="%d"/>`, 64*9525, 32*9525))
	if !strings.HasPrefix(p["word/media/folio-image1.png"], "\x89PNG") {
		t.Error("the placeholder is not embedded as a PNG")
	}
	if len(warned) != 1 || !strings.Contains(warned[0], "nope.png") {
		t.Errorf("warnings %q, want one naming the image", warned)
	}
}

// A project without a placeholder gets the one built into folio.
func TestMissingImageBuiltInPlaceholder(t *testing.T) {
	p := build(t, "![x](nope.png)\n", Options{Root: t.TempDir()})
	has(t, p["word/document.xml"], fmt.Sprintf(`<wp:extent cx="%d" cy="%d"/>`, 320*9525, 180*9525))
}

func TestRawBlocks(t *testing.T) {
	p := build(t, "before\n\n```{=openxml}\n<w:p><w:r><w:t>RAW-OOXML</w:t></w:r></w:p>\n```\n\n```{=html}\n<div>NOHTML</div>\n```\n\n```{=openxml}\n<w:p><broken\n```\n\n<div>ALSONO</div>\n\nafter\n", Options{})
	doc := p["word/document.xml"]
	has(t, doc, "<w:p><w:r><w:t>RAW-OOXML</w:t></w:r></w:p>", "before", "after")
	lacks(t, doc, "NOHTML", "ALSONO", "broken")
}

func TestTOC(t *testing.T) {
	md := "# One\n\n## Two\n\n#### Four\n"
	p := build(t, md, Options{TOC: true, Lang: "de"})
	doc := p["word/document.xml"]
	has(t, doc, "Inhaltsverzeichnis", `TOC \o "1-3" \h \z \u`, `w:fldCharType="begin"`, `w:fldCharType="separate"`, `w:fldCharType="end"`,
		`<w:hyperlink w:anchor="one"`, `<w:hyperlink w:anchor="two"`)
	lacks(t, doc, `w:anchor="four"`)
	has(t, p["word/settings.xml"], `<w:updateFields w:val="true"/>`)
	if strings.Index(doc, "Inhaltsverzeichnis") > strings.Index(doc, "Heading1") {
		t.Error("TOC is not at the start")
	}
	en := build(t, md, Options{TOC: true})
	has(t, en["word/document.xml"], ">Contents<")
	lacks(t, build(t, md, Options{})["word/document.xml"], "TOC \\o")
}

// A flattened book (issue #96): its preliminaries go before the contents,
// which list a section's title but not its intro's headings, and a
// section's headings are set in the section's fonts.
func TestBookSectionsAndContents(t *testing.T) {
	md := "# Book\n\nPrelims.\n\n## Foreword\n\n::: folio-toc\n:::\n\n" +
		":::: folio-section\n# Part One\n\nIntro.\n\n## Intro detail\n::::\n\n# Chapter One\n\n## Chapter detail\n"
	var section [6]Font
	section[0] = Font{Name: "Aptos Display", Size: 24}
	p := build(t, md, Options{TOC: true, SectionHeadings: section})
	doc := p["word/document.xml"]
	if i, j := strings.Index(doc, "Prelims."), strings.Index(doc, ">Contents<"); i < 0 || j < i {
		t.Error("the preliminaries do not come before the contents")
	}
	if i, j := strings.Index(doc, ">Contents<"), strings.Index(doc, ">Part One<"); j < i {
		t.Error("the first section comes before the contents")
	}
	has(t, doc, `w:anchor="part-one"`, `w:anchor="chapter-one"`, `w:anchor="chapter-detail"`,
		`<w:sz w:val="48"/><w:szCs w:val="48"/></w:rPr><w:t xml:space="preserve">Part One</w:t>`)
	lacks(t, doc, `w:anchor="foreword"`, `w:anchor="intro-detail"`)
	if strings.Count(doc, "Aptos Display") != 4 {
		t.Errorf("section font set beyond the section title:\n%s", doc)
	}
	// Word rebuilds the contents from the heading styles, so the headings
	// of the intro and the preliminaries have a style of their own that is
	// not an outline level.
	styles := p["word/styles.xml"]
	has(t, styles, `w:styleId="UnlistedHeading2"`, `<w:outlineLvl w:val="9"/>`)
	if n := strings.Count(doc, `<w:pStyle w:val="UnlistedHeading2"/>`); n != 2 {
		t.Errorf("%d headings in the unlisted style, want the foreword's and the intro's", n)
	}
}

// makeTemplate creates a template with docxgo: another page size and
// margins, a header, an old body, and style IDs that differ from docxgo's
// defaults, so that the writer has to find styles by name.
func makeTemplate(t *testing.T) string {
	t.Helper()
	doc := dx.NewDocument()
	sec, err := doc.DefaultSection()
	if err != nil {
		t.Fatal(err)
	}
	if err := sec.SetPageSize(domain.PageSize{Width: 8419, Height: 11906}); err != nil { // A5
		t.Fatal(err)
	}
	if err := sec.SetMargins(domain.Margins{Top: 1000, Right: 1000, Bottom: 1000, Left: 1000, Header: 500, Footer: 500}); err != nil {
		t.Fatal(err)
	}
	hdr, err := sec.Header(domain.HeaderDefault)
	if err != nil {
		t.Fatal(err)
	}
	hp, _ := hdr.AddParagraph()
	hr, _ := hp.AddRun()
	hr.SetText("TEMPLATE-HEADER")
	para, _ := doc.AddParagraph()
	run, _ := para.AddRun()
	run.SetText("OLD-BODY-TEXT")
	raw := filepath.Join(t.TempDir(), "raw.docx")
	if err := doc.SaveAs(raw); err != nil {
		t.Fatal(err)
	}

	// rename the Heading 1 style ID and add a custom style
	p, err := readPkg(mustRead(t, raw))
	if err != nil {
		t.Fatal(err)
	}
	styles := string(p.get("word/styles.xml"))
	styles = strings.ReplaceAll(styles, `w:styleId="Heading1"`, `w:styleId="Titre1"`)
	styles = strings.Replace(styles, "</w:styles>", `<w:style w:type="paragraph" w:customStyle="1" w:styleId="MyCustom"><w:name w:val="My Custom"/></w:style></w:styles>`, 1)
	p.set("word/styles.xml", []byte(styles))
	data, err := p.bytes()
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "template.docx")
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func mustRead(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestTemplate(t *testing.T) {
	tpl := makeTemplate(t)
	p := build(t, "# Title\n\nBody with a note[^1] and `code`.\n\n- item\n\n[^1]: Note.\n", Options{Template: tpl, Lang: "de-DE", Title: "Templated"})
	doc := p["word/document.xml"]
	lacks(t, doc, "OLD-BODY-TEXT")
	has(t, doc, "Body with a note",
		`<w:pStyle w:val="Titre1"/>`, // found by name, not by ID
		`w:pgSz w:w="8419" w:h="11906"`, `w:left="1000"`, `<w:headerReference`)
	lacks(t, doc, `w:pgSz w:w="11906"`)
	styles := p["word/styles.xml"]
	has(t, styles, `w:styleId="MyCustom"`, `w:styleId="Titre1"`, `w:styleId="VerbatimChar"`, `w:lang w:val="de-DE"`)
	lacks(t, styles, `w:styleId="Heading1"`)
	// the header part and the relationship to it survive
	var header string
	for name, body := range p {
		if strings.HasPrefix(name, "word/header") && strings.HasSuffix(name, ".xml") {
			header = body
		}
	}
	has(t, header, "TEMPLATE-HEADER")
	has(t, p["word/_rels/document.xml.rels"], "/header")
	has(t, p["docProps/core.xml"], "<dc:title>Templated</dc:title>")
	has(t, p["word/footnotes.xml"], "Note.")
	// the result still opens with docxgo
	path := filepath.Join(t.TempDir(), "o.docx")
	d := markdown.Parse([]byte("# T\n"))
	d.Prepare(markdown.Options{})
	if err := Write(path, d, Options{Template: tpl}); err != nil {
		t.Fatal(err)
	}
	if _, err := dx.OpenDocument(path); err != nil {
		t.Errorf("docxgo cannot open the result: %v", err)
	}
}

func TestTemplateTwice(t *testing.T) {
	// A document written from a template can itself be a template: numbering
	// and footnotes already exist then, and IDs must not collide.
	tpl := makeTemplate(t)
	first := filepath.Join(t.TempDir(), "first.docx")
	d := markdown.Parse([]byte("- a\n\n1. b\n\nx[^1]\n\n[^1]: n\n"))
	d.Prepare(markdown.Options{})
	if err := Write(first, d, Options{Template: tpl}); err != nil {
		t.Fatal(err)
	}
	second := filepath.Join(t.TempDir(), "second.docx")
	if err := Write(second, d, Options{Template: first}); err != nil {
		t.Fatal(err)
	}
	p := readParts(t, second)
	num := p["word/numbering.xml"]
	ids := regexp.MustCompile(`<w:num w:numId="(\d+)"`).FindAllStringSubmatch(num, -1)
	seen := map[string]bool{}
	for _, m := range ids {
		if seen[m[1]] {
			t.Errorf("numId %s defined twice", m[1])
		}
		seen[m[1]] = true
	}
	if n := strings.Count(p["word/footnotes.xml"], `w:type="separator"`); n != 1 {
		t.Errorf("%d separators, want 1", n)
	}
	if n := strings.Count(p["word/footnotes.xml"], `<w:footnoteRef/>`); n != 1 {
		t.Errorf("%d footnote bodies, want 1", n)
	}
}

func TestMissingTemplate(t *testing.T) {
	d := markdown.Parse([]byte("x\n"))
	d.Prepare(markdown.Options{})
	if err := Write(filepath.Join(t.TempDir(), "o.docx"), d, Options{Template: "/no/such/template.docx"}); err == nil {
		t.Error("expected an error")
	}
}

// An image alone in its paragraph gets its alt text as a caption paragraph
// below it, kept with the picture and whole on its page; an inline image
// gets none.
func TestImageCaption(t *testing.T) {
	root := t.TempDir()
	writePNG(t, filepath.Join(root, "a.png"), 20, 10)
	p := build(t, "![A fine view](a.png)\n\nSee ![icon](a.png) here.\n\n![](a.png)\n", Options{Root: root})
	doc := p["word/document.xml"]
	has(t, doc, `<w:keepNext/>`, `<w:t xml:space="preserve">A fine view</w:t>`)
	caption := regexp.MustCompile(`<w:p><w:pPr><w:pStyle w:val="Caption"/><w:keepLines/><w:jc w:val="center"/></w:pPr><w:r><w:t xml:space="preserve">([^<]*)</w:t></w:r></w:p>`)
	if got := caption.FindAllStringSubmatch(doc, -1); len(got) != 1 || got[0][1] != "A fine view" {
		t.Errorf("captions %q, want one, \"A fine view\":\n%s", got, abbreviate(doc))
	}
	lacks(t, doc, `>icon<`)
}

// A template without a caption style gets one.
func TestImageCaptionStyleAdded(t *testing.T) {
	s := parseStyles([]byte(`<w:styles xmlns:w="w"><w:style w:type="paragraph" w:styleId="Normal"><w:name w:val="Normal"/></w:style></w:styles>`))
	if id := s.imageCaption(); id != "ImageCaption" {
		t.Errorf("style %q", id)
	}
	has(t, strings.Join(s.added, ""), `w:styleId="ImageCaption"`, `<w:name w:val="Image Caption"/>`, `<w:i/>`)
}

// Word takes bookmark names of up to 40 characters. Longer identifiers
// must not be cut to a shared beginning: every heading keeps a bookmark
// of its own, and the contents and the links point to it.
func TestLongBookmarks(t *testing.T) {
	long := "bm-handbuch-leitstelle-betriebszustaende-und-sonderlagen-"
	md := "# One {#" + long + "eins}\n\n# Two {#" + long + "zwei}\n\n# Short {#short}\n\n[go](#" + long + "zwei)\n"
	doc := build(t, md, Options{TOC: true})["word/document.xml"]
	names := regexp.MustCompile(`<w:bookmarkStart w:id="\d+" w:name="([^"]+)"`).FindAllStringSubmatch(doc, -1)
	if len(names) != 3 {
		t.Fatalf("%d bookmarks, want 3", len(names))
	}
	one, two := names[0][1], names[1][1]
	if one == two {
		t.Errorf("two headings share the bookmark %q", one)
	}
	for _, n := range []string{one, two} {
		if len(n) > 40 || n[0] < 'A' || n[0] > 'z' {
			t.Errorf("bookmark %q is not a name Word takes", n)
		}
		if c := strings.Count(doc, `w:anchor="`+n+`"`); c < 1 {
			t.Errorf("nothing links to bookmark %q", n)
		}
	}
	if c := strings.Count(doc, `w:anchor="`+two+`"`); c != 2 {
		t.Errorf("%d links to the second heading, want the contents entry and the link", c)
	}
	has(t, doc, `w:name="short"`, `w:anchor="short"`)
}

// Without a template, the brand names the fonts and colors of the styles
// folio defines; a template keeps its own.
func TestBrandLook(t *testing.T) {
	md := "# One\n\nText with `code` and a [link](https://example.org).\n\n```\nblock\n```\n"
	look := Look{Font: "Corporate Sans", HeadingFont: "Fancy Display", MonoFont: "Corp Mono",
		Color: "222222", HeadingColor: "003366", LinkColor: "0055AA"}
	styles := build(t, md, Options{Look: look, TOC: true})["word/styles.xml"]
	has(t, styles,
		`<w:rPrDefault><w:rPr><w:rFonts w:ascii="Corporate Sans" w:hAnsi="Corporate Sans" w:eastAsia="Corporate Sans" w:cs="Corporate Sans"/><w:color w:val="222222"/>`,
		`<w:rFonts w:ascii="Fancy Display" w:hAnsi="Fancy Display" w:eastAsia="Fancy Display" w:cs="Fancy Display"/>`, `<w:color w:val="003366"/><w:sz w:val="32">`,
		`<w:color w:val="0055AA"/><w:u w:val="single">`,
		`w:cs="Fancy Display"/><w:b/><w:color w:val="003366"/><w:sz w:val="32"/>`, // the contents heading
		`<w:rFonts w:ascii="Corp Mono" w:hAnsi="Corp Mono" w:eastAsia="Corp Mono" w:cs="Corp Mono"/>`)
	lacks(t, styles, "Consolas", "Calibri Light", "0000FF")

	// No brand: the styles as they were.
	plain := build(t, md, Options{})["word/styles.xml"]
	has(t, plain, "Consolas", "Calibri Light", "0000FF")
	lacks(t, plain, "Corporate Sans")

	tpl := makeTemplate(t)
	styles = build(t, md, Options{Look: look, Template: tpl})["word/styles.xml"]
	lacks(t, styles, "Corporate Sans", "Fancy Display", "003366")
}

// _brand.yml's heading fonts and sizes are set on the heading's runs, over
// the heading style; inline code keeps its own font.
func TestHeadingFonts(t *testing.T) {
	var headings [6]Font
	headings[1] = Font{Name: "Aptos Display", Size: 20}
	p := build(t, "# One\n\n## Two `code`\n", Options{Headings: headings})
	doc := p["word/document.xml"]
	two := `<w:rPr><w:rFonts w:ascii="Aptos Display" w:hAnsi="Aptos Display" w:eastAsia="Aptos Display" w:cs="Aptos Display"/><w:sz w:val="40"/><w:szCs w:val="40"/></w:rPr><w:t xml:space="preserve">Two </w:t>`
	if !strings.Contains(doc, two) {
		t.Errorf("h2 font not set:\n%s", doc)
	}
	if strings.Count(doc, "Aptos Display") != 4 {
		t.Errorf("font set beyond the h2 text:\n%s", doc)
	}
	if !strings.Contains(doc, `<w:sz w:val="40"/><w:szCs w:val="40"/></w:rPr><w:t xml:space="preserve">code</w:t>`) {
		t.Errorf("code in h2 lost the size:\n%s", doc)
	}
}

// A Mermaid diagram is a picture of its own, centred, at the diagram's
// size.
func TestDiagram(t *testing.T) {
	d := markdown.Parse([]byte("```{mermaid}\nflowchart LR\n  A --> B\n```\n"))
	d.Prepare(markdown.Options{})
	path := filepath.Join(t.TempDir(), "out.docx")
	if err := Write(path, d, Options{}); err != nil {
		t.Fatal(err)
	}
	p := readParts(t, path)
	doc := p["word/document.xml"]
	m := regexp.MustCompile(`<w:jc w:val="center"/></w:pPr><w:r><w:drawing><wp:inline [^>]*><wp:extent cx="(\d+)" cy="(\d+)"/>`).FindStringSubmatch(doc)
	if m == nil {
		t.Fatalf("no centred picture:\n%s", abbreviate(doc))
	}
	w, h, _ := svgimage.Size([]byte(d.Root.FirstChild().(*markdown.Diagram).SVG))
	if m[1] != fmt.Sprint(int64(w*9525)) || m[2] != fmt.Sprint(int64(h*9525)) {
		t.Errorf("picture %s x %s EMU, want %g x %g px", m[1], m[2], w, h)
	}
	if !strings.HasPrefix(p["word/media/folio-image1.png"], "\x89PNG") {
		t.Error("no PNG of the diagram")
	}
}

// A section's title starts a new page and is set a third larger than the
// chapters' heading style, unless the brand sizes it (issue #124).
func TestSectionTitleOpensAPageInALargerSize(t *testing.T) {
	md := ":::: folio-section\n# Part One\n\n## Intro detail\n::::\n\n# Chapter One\n"
	doc := build(t, md, Options{})["word/document.xml"]
	// The fallback Heading 1 is 16pt, so the title is 21.5pt (43 half-points).
	has(t, doc, `<w:pStyle w:val="Heading1"/><w:pageBreakBefore/>`,
		`<w:sz w:val="43"/><w:szCs w:val="43"/></w:rPr><w:t xml:space="preserve">Part One</w:t>`)
	if n := strings.Count(doc, "<w:pageBreakBefore/>"); n != 1 {
		t.Errorf("%d paragraphs open a page, want the section title's", n)
	}
	var h [6]Font
	h[0].Size = 30
	has(t, build(t, md, Options{Headings: h})["word/document.xml"],
		`<w:sz w:val="80"/><w:szCs w:val="80"/></w:rPr><w:t xml:space="preserve">Part One</w:t>`)
}

// The page footer of folio.yml is the document's default footer; a template's
// own default footer gets it below its content (issues #124, #151).
func TestFooter(t *testing.T) {
	footer := markdown.Parse([]byte("Version **dev** · [site](https://example.com)"))
	footer.Prepare(markdown.Options{})
	p := build(t, "# Title\n\nText.\n", Options{Footer: footer})
	doc, part := p["word/document.xml"], p["word/folio-footer.xml"]
	has(t, doc, `<w:footerReference w:type="default" r:id="rIdQmFooter"/>`)
	has(t, part, `<w:ftr `, `>Version </w:t>`, `<w:b/>`, `>dev</w:t>`, `>site</w:t>`)
	has(t, p["word/_rels/document.xml.rels"], `Id="rIdQmFooter"`, `Target="folio-footer.xml"`)
	has(t, p["[Content_Types].xml"], `PartName="/word/folio-footer.xml"`)
	lacks(t, p["word/folio-footer.xml"], "Text.")

	// Without a footer, the page number is still there.
	has(t, build(t, "Text.\n", Options{})["word/folio-footer.xml"], `<w:fldSimple w:instr=" PAGE ">`)

	// A template's own footer stays, and the page footer is added to it
	// (issue #151).
	tpl := makeTemplateWithFooter(t, "TEMPLATE-FOOTER")
	p = build(t, "Text.\n", Options{Template: tpl, Footer: footer, Margins: func(b []byte) []byte {
		return bytes.ReplaceAll(b, []byte("Version"), []byte("REWRITTEN"))
	}})
	if _, ok := p["word/folio-footer.xml"]; ok {
		t.Error("the template's footer was replaced")
	}
	if n := strings.Count(p["word/document.xml"], `<w:footerReference w:type="default"`); n != 1 {
		t.Errorf("%d default footers, want 1", n)
	}
	var footers string
	for name, part := range p {
		if strings.HasPrefix(name, "word/footer") {
			footers += part
		}
	}
	has(t, footers, "TEMPLATE-FOOTER", `>Version </w:t>`, `>dev</w:t>`)
	if i, j := strings.Index(footers, "TEMPLATE-FOOTER"), strings.Index(footers, ">Version "); i > j {
		t.Error("the page footer comes before the template's")
	}
}

// The page number sits at the outer edge: on the right of odd pages, on the
// left of even ones; the footer text is centered (issue #224).
func TestFooterPageNumbers(t *testing.T) {
	footer := markdown.Parse([]byte("Version dev"))
	footer.Prepare(markdown.Options{})
	p := build(t, "Text.\n", Options{Footer: footer})
	has(t, p["word/document.xml"],
		`<w:footerReference w:type="default" r:id="rIdQmFooter"/>`,
		`<w:footerReference w:type="even" r:id="rIdQmFooterEven"/>`)
	has(t, p["word/_rels/document.xml.rels"], `Target="folio-footer-even.xml"`)
	has(t, p["[Content_Types].xml"], `PartName="/word/folio-footer-even.xml"`)
	has(t, p["word/settings.xml"], `<w:evenAndOddHeaders/>`)
	for name, jc := range map[string]string{"word/folio-footer.xml": "right", "word/folio-footer-even.xml": "left"} {
		has(t, p[name], `>Version dev</w:t>`, `<w:jc w:val="`+jc+`"/></w:pPr><w:fldSimple w:instr=" PAGE ">`)
	}
	has(t, p["word/folio-footer.xml"], `<w:pStyle w:val="FolioFooter"/>`)
	has(t, p["word/styles.xml"], `w:styleId="FolioFooter"`, `<w:jc w:val="center"/>`)
}

// A template's own footer without a page number gets folio's at the outer
// edge; even pages get a copy of the template's footer for it (issue #241).
func TestTemplateFooterGetsPageNumbers(t *testing.T) {
	footer := markdown.Parse([]byte("Version dev"))
	footer.Prepare(markdown.Options{})
	p := build(t, "Text.\n", Options{Template: makeTemplateWithFooter(t, "TEMPLATE-FOOTER"), Footer: footer})
	m := defaultFooter.FindStringSubmatch(p["word/document.xml"])
	if m == nil {
		t.Fatalf("no default footer:\n%s", p["word/document.xml"])
	}
	var def string
	for name, part := range p {
		if strings.HasPrefix(name, "word/footer") && strings.Contains(part, "TEMPLATE-FOOTER") {
			def = part
		}
	}
	has(t, p["word/document.xml"], `<w:footerReference w:type="even" r:id="rIdQmFooterEven"/>`)
	has(t, p["word/settings.xml"], `<w:evenAndOddHeaders/>`)
	has(t, p["[Content_Types].xml"], `PartName="/word/folio-footer-even.xml"`)
	for part, jc := range map[string]string{def: "right", p["word/folio-footer-even.xml"]: "left"} {
		has(t, part, "TEMPLATE-FOOTER", `>Version dev</w:t>`, `<w:jc w:val="`+jc+`"/></w:pPr><w:fldSimple w:instr=" PAGE ">`)
		if n := strings.Count(part, ` PAGE `); n != 1 {
			t.Errorf("%d page numbers, want 1:\n%s", n, part)
		}
	}

	// A template's footer with a page number of its own gets none from folio.
	p = build(t, "Text.\n", Options{Template: makeTemplateWithFooter(t, "TEMPLATE-FOOTER"), Margins: func(b []byte) []byte {
		return bytes.Replace(b, []byte("</w:p>"), []byte(`<w:r><w:fldChar w:fldCharType="begin"/></w:r><w:r><w:instrText xml:space="preserve"> PAGE \* Arabic </w:instrText></w:r><w:r><w:fldChar w:fldCharType="end"/></w:r></w:p>`), 1)
	}})
	lacks(t, p["word/document.xml"], `w:type="even"`)
	if _, ok := p["word/folio-footer-even.xml"]; ok {
		t.Error("folio added a page number to a footer that has one")
	}
}

// A template's header stays on even pages once they have a footer of their
// own (issue #224).
func TestFooterPageNumbersKeepTheHeader(t *testing.T) {
	tpl := makeTemplateWithHeader(t, "TEMPLATE-HEADER")
	p := build(t, "Text.\n", Options{Template: tpl})
	m := regexp.MustCompile(`<w:headerReference w:type="default" r:id="([^"]+)"`).FindStringSubmatch(p["word/document.xml"])
	if m == nil {
		t.Fatalf("no default header:\n%s", p["word/document.xml"])
	}
	has(t, p["word/document.xml"], `<w:headerReference w:type="even" r:id="`+m[1]+`"`)
}

func makeTemplateWithFooter(t *testing.T, text string) string {
	t.Helper()
	return makeTemplateWith(t, text, func(sec domain.Section) (domain.Footer, error) { return sec.Footer(domain.FooterDefault) })
}

func makeTemplateWithHeader(t *testing.T, text string) string {
	t.Helper()
	return makeTemplateWith(t, text, func(sec domain.Section) (domain.Header, error) { return sec.Header(domain.HeaderDefault) })
}

// makeTemplateWith writes a template whose default section has text in the
// margin part that part returns.
func makeTemplateWith[M interface {
	AddParagraph() (domain.Paragraph, error)
}](t *testing.T, text string, part func(domain.Section) (M, error)) string {
	t.Helper()
	doc := dx.NewDocument()
	sec, err := doc.DefaultSection()
	if err != nil {
		t.Fatal(err)
	}
	ftr, err := part(sec)
	if err != nil {
		t.Fatal(err)
	}
	fp, _ := ftr.AddParagraph()
	fr, _ := fp.AddRun()
	fr.SetText(text)
	path := filepath.Join(t.TempDir(), "footer.docx")
	if err := doc.SaveAs(path); err != nil {
		t.Fatal(err)
	}
	return path
}

// Margins rewrites a template's headers and footers (issue #124).
func TestTemplateMargins(t *testing.T) {
	tpl := makeTemplateWithFooter(t, "Version {{version}}")
	p := build(t, "Text.\n", Options{Template: tpl, Margins: func(b []byte) []byte {
		return bytes.ReplaceAll(b, []byte("{{version}}"), []byte("dev"))
	}})
	var margins string
	for name, part := range p {
		if strings.HasPrefix(name, "word/footer") || strings.HasPrefix(name, "word/header") {
			margins += part
		}
	}
	has(t, margins, "Version dev")
	lacks(t, p["word/document.xml"], "Version dev")
}

// An image in a heading keeps its size, and an em there is the heading's
// font size, as in the PDF (issue #149).
func TestHeadingImage(t *testing.T) {
	root := t.TempDir()
	writePNG(t, filepath.Join(root, "a.png"), 200, 100)
	doc := build(t, "# Call ![](a.png){height=2em}\n", Options{Root: root})["word/document.xml"]
	has(t, doc, fmt.Sprintf(`<wp:extent cx="%d" cy="%d"/>`, 64*12700, 32*12700)) // 2em of 16 pt
}

// RENDER.DRAFT.7: a bookmarked page's 🔖 is a frame at the top right of
// the page its title is on, out of the text's flow.
func TestBookmarkFrame(t *testing.T) {
	doc := build(t, "# Marked\n\n::: {.folio-bookmark}\n🔖\n:::\n\nText\n", Options{})["word/document.xml"]
	frame := regexp.MustCompile(`<w:p><w:pPr><w:framePr [^>]*/>.*?</w:p>`).FindString(doc)
	has(t, frame, `w:vAnchor="page"`, `w:hAnchor="margin"`, `w:xAlign="right"`, "🔖")
	if title, mark, text := strings.Index(doc, "Marked"), strings.Index(doc, "🔖"), strings.Index(doc, "Text"); title > mark || mark > text {
		t.Errorf("title at %d, 🔖 at %d, text at %d", title, mark, text)
	}
	if strings.Count(doc, "🔖") != 1 {
		t.Errorf("🔖 written more than once:\n%s", doc)
	}
}

// Issue #234: a span's color attribute colors its text; a link in it keeps
// the link's color.
func TestSpanColor(t *testing.T) {
	doc := build(t, "A [red **bold** [link](https://x.org)]{color=#d81a1a} [crimson]{color=crimson} [none]{color=nocolor}\n", Options{})["word/document.xml"]
	has(t, doc, `<w:rPr><w:color w:val="D81A1A"/></w:rPr><w:t xml:space="preserve">red </w:t>`,
		`<w:b/><w:color w:val="D81A1A"/>`, `<w:color w:val="DC143C"/>`)
	has(t, doc, `<w:rPr><w:rStyle w:val="Hyperlink"/></w:rPr><w:t xml:space="preserve">link`)
	if n := strings.Count(doc, "<w:color "); n != 4 {
		t.Errorf("%d colored runs, want 4: red, bold, the space and crimson", n)
	}
}

// A span's background-color shades its text; foreground-color is color.
func TestSpanBackgroundColor(t *testing.T) {
	doc := build(t, "[a]{foreground-color=red background-color=#ffd} [b]{background-color=nocolor}\n", Options{})["word/document.xml"]
	has(t, doc, `<w:rPr><w:color w:val="FF0000"/><w:shd w:val="clear" w:color="auto" w:fill="FFFFDD"/></w:rPr><w:t xml:space="preserve">a</w:t>`)
	if n := strings.Count(doc, "<w:shd "); n != 1 {
		t.Errorf("%d shaded runs, want 1", n)
	}
}

// Issue #239: a callout's color is its left bar's, its background-color the
// title row's fill, or the body's without a title.
func TestCalloutColors(t *testing.T) {
	doc := build(t, "::: {.callout-note title=T color=red background-color=gold}\nA\n:::\n\n::: {.callout background-color=#ffd}\nB\n:::\n", Options{})["word/document.xml"]
	has(t, doc, border("left", "single", 24, "FF0000"), `w:fill="FFD700"`, `w:fill="FFFFDD"`)
	lacks(t, doc, `w:color="0D6EFD"`)
}

// A volume's title opens a page and is set a third larger than a
// section's; the headings of its preliminaries are not listed (issue #273).
func TestVolumeTitle(t *testing.T) {
	md := "::: folio-toc\n:::\n\n:::: folio-volume\n# User {#u}\n\n## Welcome {#w}\n::::\n\n# Chapter One {#c}\n"
	doc := build(t, md, Options{TOC: true})["word/document.xml"]
	// The fallback Heading 1 is 16pt, so the title is 28.4pt (57 half-points).
	has(t, doc, "<!--folio-volume--><w:p><w:pPr><w:pStyle w:val=\"Heading1\"/><w:pageBreakBefore/>",
		`<w:sz w:val="57"/><w:szCs w:val="57"/></w:rPr><w:t xml:space="preserve">User</w:t>`)
	lacks(t, doc, `<w:pStyle w:val="Heading2"/>`)
	lacks(t, doc, `w:anchor="w"`)
}
