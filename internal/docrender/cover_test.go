package docrender

import (
	"archive/zip"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/christophberger-ailab/foolscap-folio/internal/markdown"
	"golang.org/x/image/font/gofont/gomono"
)

// A cover text wraps to its column, is centered in it if asked, and its
// first line's top is at the column's top.
func TestCoverLines(t *testing.T) {
	w := testWriter(t)
	text := CoverText{Text: "A rather long book title that cannot fit on one line", Size: 36, X: 0.1, Y: 0.3, W: 0.8, Center: true}
	lines, bottom, err := w.coverLines(text, "title", 0, 0, pageW, pageH)
	if err != nil {
		t.Fatal(err)
	}
	if len(lines) < 2 {
		t.Fatalf("not wrapped: %v", lines)
	}
	for _, l := range lines {
		if l.width > 0.8*pageW+0.01 || math.Abs(l.x+l.width/2-pageW/2) > 0.01 {
			t.Errorf("line %q at %.1f, %.1f wide: not centered in the column", l.text, l.x, l.width)
		}
	}
	if top := lines[0].baseline - w.fonts["title"].ascent*36; math.Abs(top-0.3*pageH) > 0.01 {
		t.Errorf("first line top %.1f, want %.1f", top, 0.3*pageH)
	}
	if bottom <= lines[len(lines)-1].baseline {
		t.Errorf("bottom %.1f above the last baseline", bottom)
	}

	// Left-aligned text starts at the column's left edge, here mapped onto
	// an image that does not start at the page's corner.
	text.Center, text.Text = false, "Short"
	lines, _, err = w.coverLines(text, "title", 100, 50, 200, 400)
	if err != nil {
		t.Fatal(err)
	}
	if len(lines) != 1 || lines[0].x != 120 || math.Abs(lines[0].baseline-w.fonts["title"].ascent*36-170) > 0.01 {
		t.Errorf("lines %+v", lines)
	}

	// Placed by its baseline, as an SVG text is.
	text.Baseline = true
	if lines, _, _ = w.coverLines(text, "title", 100, 50, 200, 400); math.Abs(lines[0].baseline-170) > 0.01 {
		t.Errorf("baseline %.2f, want 170", lines[0].baseline)
	}
}

func TestPDFCoverTitleAndHeadingFonts(t *testing.T) {
	dir := t.TempDir()
	mono := filepath.Join(dir, "mono.ttf")
	os.WriteFile(mono, gomono.TTF, 0o644)
	doc := &Document{Blocks: []Node{
		{T: "Header", C: []byte(`[2,["h",[],[]],[{"t":"Str","c":"Heading"}]]`)},
		{T: "Para", C: []byte(`[{"t":"Link","c":[["",[],[]],[{"t":"Str","c":"Back"}],["#book",""]]}]`)},
	}}
	out := filepath.Join(dir, "out.pdf")
	cover := Cover{
		Title:    CoverText{Text: "Book", Size: 40, X: 0.1, Y: 0.3, W: 0.8, Center: true},
		Subtitle: CoverText{Text: "For developers", Size: 20, X: 0.1, W: 0.8, Center: true, Below: true},
		Anchor:   "book",
	}
	err := PDF(out, doc, Options{Cover: cover, Title: "Book", Fonts: map[string]string{"h2": mono}, Sizes: map[string]float64{"h2": 30}})
	if err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(out)
	if !strings.Contains(string(b), "/BaseFont /GoMono") {
		t.Error("h2 font not embedded")
	}
	if n := strings.Count(string(b), "/Type /Page\n"); n != 2 {
		t.Errorf("%d pages, want cover and body", n)
	}
}

func TestHeadingRoleAndSize(t *testing.T) {
	w := testWriter(t)
	w.sizes = map[string]float64{"h3": 25}
	var traced []piece
	w.trace = func(p []piece) { traced = append(traced, p...) }
	y := w.y
	if err := w.body([]Block{{Level: 3, Runs: []Run{{Text: "Three"}}}}); err != nil {
		t.Fatal(err)
	}
	if len(traced) != 1 || traced[0].Role != "h3" {
		t.Fatalf("traced %+v", traced)
	}
	// 12pt above, then one line of 25pt.
	if got := w.y - y; got < 12+25*1.35 {
		t.Errorf("heading took %.1fpt", got)
	}
}

func TestCoverDOCXTitleWithoutImage(t *testing.T) {
	path := filepath.Join(t.TempDir(), "book.docx")
	writeDOCX(t, path, `<w:p><w:r><w:t>Body</w:t></w:r></w:p><w:sectPr><w:pgSz w:w="11906" w:h="16838"/></w:sectPr>`)
	cover := Cover{
		Title:    CoverText{Text: "Tom & Jerry", Font: "Aptos Display", Size: 36, Color: [3]uint8{0x12, 0x34, 0x56}, X: 0.1, Y: 0.3, W: 0.8, Center: true},
		Subtitle: CoverText{Text: "For developers", Size: 18, X: 0.1, W: 0.8, Center: true, Below: true},
		Anchor:   "book",
	}
	if err := CoverDOCX(path, cover); err != nil {
		t.Fatal(err)
	}
	parts := readDOCX(t, path)
	doc := parts["word/document.xml"]
	frame := `<w:framePr w:w="9525" w:wrap="around" w:hAnchor="page" w:vAnchor="page" w:x="1191" w:y="5051"/>`
	for _, want := range []string{
		frame, `<w:jc w:val="center"/>`, `w:ascii="Aptos Display"`, `<w:color w:val="123456"/>`, `<w:sz w:val="72"/>`,
		`<w:t xml:space="preserve">Tom &amp; Jerry</w:t>`, `<w:sz w:val="36"/>`, `w:name="book"`, `w:val="nextPage"`,
	} {
		if !strings.Contains(doc, want) {
			t.Errorf("missing %s", want)
		}
	}
	// The subtitle follows in the title's frame: Word joins paragraphs
	// with the same frame properties.
	if strings.Count(doc, frame) != 2 {
		t.Errorf("subtitle not in the title's frame:\n%s", doc)
	}
	if strings.Contains(doc, "<w:drawing>") || parts["word/media/folio-cover.png"] != "" {
		t.Error("image added without one")
	}
	if strings.Index(doc, "Tom &amp;") > strings.Index(doc, "Body") {
		t.Error("cover after the body")
	}
}

func writeDOCX(t *testing.T, path, body string) {
	t.Helper()
	parts := map[string]string{
		"word/document.xml":            `<w:document xmlns:w="` + wordNS + `"><w:body>` + body + `</w:body></w:document>`,
		"word/_rels/document.xml.rels": `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"></Relationships>`,
		"[Content_Types].xml":          `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"></Types>`,
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	for name, s := range parts {
		w, _ := zw.Create(name)
		io.WriteString(w, s)
	}
	zw.Close()
	f.Close()
}

func readDOCX(t *testing.T, path string) map[string]string {
	t.Helper()
	z, err := zip.OpenReader(path)
	if err != nil {
		t.Fatal(err)
	}
	defer z.Close()
	got := map[string]string{}
	for _, f := range z.File {
		r, _ := f.Open()
		b, _ := io.ReadAll(r)
		r.Close()
		got[f.Name] = string(b)
	}
	return got
}

// Each volume of a bundle opens on its book's cover, in a section of its
// own with blank headers and footers, at the volume marks the DOCX writer
// leaves; the body's section ends before it, its page numbering not
// restarted (issue #279).
func TestCoverDOCXVolumes(t *testing.T) {
	path := filepath.Join(t.TempDir(), "bundle.docx")
	title := func(s string) string {
		return markdown.VolumeMark + `<w:p><w:pPr><w:pStyle w:val="Heading1"/><w:pageBreakBefore/></w:pPr><w:r><w:t>` + s + `</w:t></w:r></w:p>`
	}
	writeDOCX(t, path, `<w:p><w:r><w:t>Front</w:t></w:r></w:p>`+title("User")+`<w:p><w:r><w:t>Text</w:t></w:r></w:p>`+title("Admin")+
		`<w:sectPr xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><w:footerReference w:type="default" r:id="rId9"/><w:pgSz w:w="11906" w:h="16838"/><w:pgNumType w:start="1"/></w:sectPr>`)
	cover := func(s string) Cover { return Cover{Title: CoverText{Text: s, Size: 36, X: 0.1, Y: 0.3, W: 0.8}} }
	if err := CoverDOCX(path, cover("Superguide"), cover("User Guide"), cover("Admin Guide")); err != nil {
		t.Fatal(err)
	}
	parts := readDOCX(t, path)
	doc := parts["word/document.xml"]
	rest := doc
	for _, want := range []string{">Superguide<", ">Front<", ">User Guide<", "<w:sectPr", ">User<", ">Text<", ">Admin Guide<", "<w:sectPr", ">Admin<"} {
		i := strings.Index(rest, want)
		if i < 0 {
			t.Fatalf("missing %q, or out of order, in:\n%s", want, doc)
		}
		rest = rest[i+len(want):]
	}
	if n := strings.Count(doc, "<w:sectPr"); n != 6 {
		t.Errorf("%d sections, want the cover's, two per volume and the body's", n)
	}
	if n := strings.Count(doc, `rId9`); n != 3 {
		t.Errorf("the body's footer in %d sections, want 3", n)
	}
	if n := strings.Count(doc, `w:start=`); n != 1 {
		t.Errorf("page numbering restarted %d times, want once", n)
	}
	for _, gone := range []string{markdown.VolumeMark, "<w:pageBreakBefore/>"} {
		if strings.Contains(doc, gone) {
			t.Errorf("%s left in:\n%s", gone, doc)
		}
	}
	if n := strings.Count(doc, `<w:headerReference w:type="even"`); n != 2 {
		t.Errorf("%d volume covers with a blank even-page header, want 2", n)
	}
	var blank int
	for name, s := range parts {
		if strings.HasPrefix(name, "word/folio-blank-") && strings.Contains(parts["[Content_Types].xml"], `PartName="/`+name+`"`) &&
			strings.Contains(parts["word/_rels/document.xml.rels"], `Target="`+strings.TrimPrefix(name, "word/")+`"`) && s != "" {
			blank++
		}
	}
	if blank != 2 {
		t.Errorf("%d blank header and footer parts, want 2", blank)
	}
	if err := CoverDOCX(path, cover("Superguide"), cover("One")); err == nil {
		t.Error("no error for a cover without a volume")
	}
}
