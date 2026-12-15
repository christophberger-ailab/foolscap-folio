package docx

import (
	"bytes"
	"cmp"
	"crypto/sha256"
	"encoding/xml"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"
	"unicode"

	"github.com/yuin/goldmark/ast"
	east "github.com/yuin/goldmark/extension/ast"

	"github.com/christophberger-ailab/foolscap-folio/internal/markdown"
)

// writer turns a syntax tree into WordprocessingML.
type writer struct {
	doc    *markdown.Document
	src    []byte
	opt    Options
	styles *styleSet
	textW  int // text area width in twips
	textH  int // text area height in twips

	out  *bytes.Buffer // where blocks are written; swapped to capture
	lead string        // XML to put at the start of the next paragraph
	err  error

	rels    []relationship
	evenOdd bool              // even pages have footers of their own
	relIDs  map[string]string // external URL -> relationship ID
	media   []mediaFile
	bmID    int
	drawID  int
	// prelims is true while the writer is in a book's preliminaries,
	// before the contents marker.
	prelims  bool
	imgTypes map[string]string // extension -> content type

	// numbering
	hasNumbering bool
	absBase      int // first free abstractNumId
	numBase      int // last used numId
	bulletNum    int
	orderedAbs   int
	absDefs      []string
	nums         []string
	numCount     int

	// footnotes
	fnDefs   map[int]*east.Footnote
	fnBase   int // last used footnote ID
	fnCount  int
	fnXML    []string
	fnSource *pkg

	// comments (see comments.go)
	commentXML  []string
	commentBase int // first free comment ID
	commentOpen int // the comment whose passage goes on, -1 for none
}

type mediaFile struct {
	name string
	data []byte
}

// ctx is what nested blocks inherit.
type ctx struct {
	style  string // paragraph style that overrides the body style
	width  int    // width of the container in twips; 0: the text area's
	indent int    // extra left indent in twips
	quote  int    // block quote depth
	depth  int    // list depth
	cell   bool   // inside a table cell: compact paragraphs
	note   bool   // inside a footnote: no relationships available
}

func newWriter(d *markdown.Document, o Options, p *pkg, st *styleSet, textW int) *writer {
	w := &writer{
		doc: d, src: d.Source, opt: o, styles: st, textW: textW,
		out: &bytes.Buffer{}, relIDs: map[string]string{}, imgTypes: map[string]string{},
		fnDefs: map[int]*east.Footnote{}, fnSource: p, commentOpen: -1,
	}
	if cm := p.get(relTarget(p, relComments)); cm != nil {
		w.commentBase = maxMatch(cm, reCommentID) + 1
	}
	numPart := p.get(numberingPart(p))
	w.hasNumbering = numPart != nil
	w.absBase = maxMatch(numPart, reAbsID) + 1
	w.numBase = maxMatch(numPart, reNumID)
	if fn := p.get(footnotePart(p)); fn != nil {
		w.fnBase = max(maxMatch(fn, reFootnoteID), 0)
	}
	return w
}

var (
	reAbsID      = regexp.MustCompile(`<w:abstractNum\s[^>]*?w:abstractNumId="(\d+)"`)
	reNumID      = regexp.MustCompile(`<w:num\s[^>]*?w:numId="(\d+)"`)
	reFootnoteID = regexp.MustCompile(`<w:footnote\s[^>]*?w:id="(-?\d+)"`)
)

func maxMatch(data []byte, re *regexp.Regexp) int {
	m := 0
	for _, s := range re.FindAllSubmatch(data, -1) {
		if v, err := strconv.Atoi(string(s[1])); err == nil {
			m = max(m, v)
		}
	}
	return m
}

func (w *writer) fail(err error) {
	if w.err == nil {
		w.err = err
	}
}

// capture runs f with a fresh output buffer and returns what it wrote.
func (w *writer) capture(f func()) string {
	saved, lead := w.out, w.lead
	w.out = &bytes.Buffer{}
	w.lead = ""
	f()
	s := w.out.String()
	w.out, w.lead = saved, lead
	return s
}

// document writes the whole body.
func (w *writer) document() {
	_ = ast.Walk(w.doc.Root, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if f, ok := n.(*east.Footnote); ok && entering {
			w.fnDefs[f.Index] = f
		}
		return ast.WalkContinue, nil
	})
	// A book's contents go where its marker is, after the preliminaries;
	// any other document starts with them.
	w.prelims = markdown.TOCMarker(w.doc.Root) != nil
	if w.opt.TOC && !w.prelims {
		w.toc()
	}
	w.blocks(w.doc.Root, ctx{})
}

func (w *writer) blocks(parent ast.Node, c ctx) {
	for ch := parent.FirstChild(); ch != nil; ch = ch.NextSibling() {
		w.block(ch, c)
	}
}

func (w *writer) block(n ast.Node, c ctx) {
	switch n := n.(type) {
	case *ast.Heading:
		w.heading(n, c)
	case *ast.Paragraph, *ast.TextBlock:
		w.paragraph(n, c)
	case *ast.Blockquote:
		c.style = w.styles.quote()
		c.quote++
		w.blocks(n, c)
	case *ast.List:
		w.list(n, c)
	case *ast.FencedCodeBlock:
		info := markdown.CodeInfo(n, w.src)
		switch {
		case info.Raw == "openxml":
			w.rawXML(markdown.Code(n, w.src))
		case info.Raw != "":
			// raw HTML and other formats do not belong in a DOCX
		default:
			w.code(markdown.Code(n, w.src), c)
		}
	case *markdown.Diagram:
		w.diagram(n, c)
	case *ast.CodeBlock:
		w.code(markdown.Code(n, w.src), c)
	case *ast.ThematicBreak:
		w.para(pPr{style: c.style, indent: c.indent, border: true, before: 120, after: 120, spacing: true}, "")
	case *ast.HTMLBlock, *east.FootnoteList:
		// raw HTML is ignored; footnotes are placed where they are cited
	case *east.Table:
		w.table(n, c)
	case *east.DefinitionList:
		w.definitions(n, c)
	case *markdown.Div:
		w.div(n, c)
	default:
		w.blocks(n, c)
	}
}

func (w *writer) div(n *markdown.Div, c ctx) {
	if markdown.IsPageBreak(n) {
		w.para(pPr{}, `<w:r><w:br w:type="page"/></w:r>`)
		return
	}
	if n.Attrs.Has(markdown.TOCClass) {
		w.prelims = false
		if w.opt.TOC {
			w.toc()
		}
		return
	}
	if n.Attrs.Has(markdown.BookmarkClass) {
		w.bookmarkFrame()
		return
	}
	if id := n.Attrs.ID; id != "" {
		w.lead += w.bookmarkStart(id)
		bm := w.bmID
		defer func() { w.lead += fmt.Sprintf(`<w:bookmarkEnd w:id="%d"/>`, bm) }()
	}
	if cal, ok := markdown.CalloutOf(n); ok {
		w.callout(n, cal, c)
		return
	}
	w.blocks(n, c)
}

// bookmarkFrame writes a bookmarked page's 🔖 as a frame at the right
// margin, in the top margin of the page: Word sets a frame on the page its
// paragraph falls on, which is the page of the title it follows, and keeps
// it out of the text's flow (spec-render.yaml DRAFT 7).
func (w *writer) bookmarkFrame() {
	w.para(pPr{corner: true, spacing: true, jc: "right"}, `<w:r><w:rPr><w:rFonts w:ascii="Segoe UI Emoji" w:hAnsi="Segoe UI Emoji" w:eastAsia="Segoe UI Emoji" w:cs="Segoe UI Emoji"/><w:sz w:val="32"/></w:rPr><w:t>🔖</w:t></w:r>`)
}

func (w *writer) heading(n *ast.Heading, c ctx) {
	level := min(max(n.Level, 1), 6)
	var content bytes.Buffer
	id := markdown.HeadingID(n)
	if id != "" {
		content.WriteString(w.bookmarkStart(id))
	}
	font, style := w.opt.Headings[level-1], w.styles.heading(level)
	// A section's headings are set in the section's fonts, and so are a
	// volume's. The headings of their intros and of the preliminaries
	// stay out of the contents.
	volume := markdown.InVolume(n)
	section := volume || markdown.InSection(n)
	// A section's title opens a page and is larger than a chapter's, and
	// a volume's is larger still.
	title := section && level == 1
	if section {
		s := w.opt.SectionHeadings[level-1]
		font.Name = cmpOr(s.Name, font.Name)
		switch {
		case s.Size > 0:
			font.Size = s.Size
		case title:
			font.Size = cmp.Or(font.Size, w.styles.size(style), 16) * sectionScale
		}
		if volume && title {
			font.Size *= sectionScale
		}
	}
	if w.prelims || section && level > 1 {
		style = w.styles.unlistedHeading(level)
	}
	w.inlines(&content, n, runProps{font: font, em: cmp.Or(font.Size, w.styles.size(style))}, c)
	if id != "" {
		fmt.Fprintf(&content, `<w:bookmarkEnd w:id="%d"/>`, w.bmID)
	}
	if volume && title {
		// Where the volume's cover goes (docrender.CoverDOCX).
		w.out.WriteString(markdown.VolumeMark)
	}
	w.para(pPr{style: style, pageBreak: title}, content.String())
}

// sectionScale is how much larger than a chapter's title a section's is,
// unless the brand sets its size.
const sectionScale = 4.0 / 3

// bookmarkStart returns the start tag of a new bookmark; the matching end
// tag uses w.bmID, which stays until the next bookmark starts.
func (w *writer) bookmarkStart(id string) string {
	w.bmID++
	return fmt.Sprintf(`<w:bookmarkStart w:id="%d" w:name="%s"/>`, w.bmID, esc(bookmarkName(id)))
}

// bookmarkName is the bookmark for an identifier. Word takes names of up
// to 40 characters that start with a letter; any other identifier is cut
// and gets a checksum, so that two long identifiers with the same
// beginning keep bookmarks of their own.
func bookmarkName(id string) string {
	r := []rune(id)
	if len(r) > 0 && len(r) <= 40 && unicode.IsLetter(r[0]) {
		return id
	}
	sum := sha256.Sum256([]byte(id))
	return fmt.Sprintf("bm_%s_%x", string(r[:min(len(r), 28)]), sum[:4])
}

func (w *writer) paragraph(n ast.Node, c ctx) {
	var content bytes.Buffer
	w.inlines(&content, n, runProps{}, c)
	pp := w.paraProps(c)
	if onlyImage(n, w.src) {
		pp.jc = "center"
	}
	caption, figure := markdown.FigureCaption(n, w.src)
	figure = figure && !c.cell && !c.note
	pp.keepNext = pp.keepNext || figure
	w.para(pp, content.String())
	if figure {
		cp := w.paraProps(c)
		cp.style, cp.jc, cp.keepLines = w.styles.imageCaption(), "center", true
		w.para(cp, w.run(runProps{}, caption))
	}
}

// onlyImage reports whether a paragraph holds nothing but images.
func onlyImage(n ast.Node, src []byte) bool {
	img := false
	for ch := n.FirstChild(); ch != nil; ch = ch.NextSibling() {
		switch ch := ch.(type) {
		case *ast.Image:
			img = true
		case *ast.Text:
			if strings.TrimSpace(string(ch.Segment.Value(src))) != "" {
				return false
			}
		default:
			return false
		}
	}
	return img
}

// room is the width (in twips) a paragraph's content has in a context:
// its container's, less its indents. A quote is indented on both sides.
func (w *writer) room(c ctx) int {
	r := cmp.Or(c.width, w.textW) - c.indent
	if c.quote > 0 {
		r -= 567 * (c.quote + 1)
	}
	return max(r, 1440)
}

// paraProps are the properties of an ordinary paragraph in a context.
func (w *writer) paraProps(c ctx) pPr {
	pp := pPr{style: c.style, indent: c.indent + 567*max(c.quote-1, 0)}
	if pp.style == "" {
		pp.style = w.styles.body()
	}
	if c.cell {
		pp.spacing, pp.before, pp.after = true, 40, 40
	}
	return pp
}

// pPr are paragraph properties, written in the order the schema demands.
type pPr struct {
	style     string
	pageBreak bool // the paragraph opens a page
	corner    bool // a frame at the right margin, in the top margin of its page
	keepNext  bool
	keepLines bool // the paragraph is not split across pages
	numID     int  // 0: not numbered
	ilvl      int
	border    bool // bottom rule
	shade     string
	spacing   bool
	before    int
	after     int
	indent    int
	hanging   int
	jc        string
}

func (p pPr) String() string {
	var b strings.Builder
	if p.style != "" {
		fmt.Fprintf(&b, `<w:pStyle w:val="%s"/>`, esc(p.style))
	}
	if p.keepNext {
		b.WriteString(`<w:keepNext/>`)
	}
	if p.keepLines {
		b.WriteString(`<w:keepLines/>`)
	}
	if p.pageBreak { // after keepNext and keepLines, as the schema orders them
		b.WriteString(`<w:pageBreakBefore/>`)
	}
	if p.corner { // 340 twips is about 6 mm from the page's top edge
		b.WriteString(`<w:framePr w:wrap="around" w:vAnchor="page" w:hAnchor="margin" w:xAlign="right" w:y="340"/>`)
	}
	if p.numID > 0 {
		fmt.Fprintf(&b, `<w:numPr><w:ilvl w:val="%d"/><w:numId w:val="%d"/></w:numPr>`, p.ilvl, p.numID)
	}
	if p.border {
		b.WriteString(`<w:pBdr><w:bottom w:val="single" w:sz="6" w:space="1" w:color="808080"/></w:pBdr>`)
	}
	if p.shade != "" {
		fmt.Fprintf(&b, `<w:shd w:val="clear" w:color="auto" w:fill="%s"/>`, p.shade)
	}
	if p.spacing {
		fmt.Fprintf(&b, `<w:spacing w:before="%d" w:after="%d"/>`, p.before, p.after)
	}
	if p.indent > 0 || p.hanging > 0 {
		fmt.Fprintf(&b, `<w:ind w:left="%d"`, p.indent)
		if p.hanging > 0 {
			fmt.Fprintf(&b, ` w:hanging="%d"`, p.hanging)
		}
		b.WriteString(`/>`)
	}
	if p.jc != "" {
		fmt.Fprintf(&b, `<w:jc w:val="%s"/>`, p.jc)
	}
	if b.Len() == 0 {
		return ""
	}
	return "<w:pPr>" + b.String() + "</w:pPr>"
}

// para writes one paragraph, with whatever lead-in XML is pending (the
// bookmark of a div, the reference mark of a footnote).
func (w *writer) para(pp pPr, content string) {
	w.out.WriteString("<w:p>")
	w.out.WriteString(pp.String())
	w.out.WriteString(w.lead)
	w.lead = ""
	w.out.WriteString(content)
	w.out.WriteString("</w:p>")
}

// spacer separates a table from what follows it; Word merges adjacent
// tables and ends a cell or the body only with a paragraph.
func (w *writer) spacer() {
	w.out.WriteString(`<w:p><w:pPr><w:spacing w:before="0" w:after="0" w:line="120" w:lineRule="exact"/></w:pPr></w:p>`)
}

// code writes a code block as one monospace paragraph with line breaks.
func (w *writer) code(text string, c ctx) {
	text = strings.TrimRight(text, "\r\n")
	var content strings.Builder
	for i, line := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		if i > 0 {
			content.WriteString(`<w:r><w:br/></w:r>`)
		}
		if line == "" {
			continue
		}
		content.WriteString(`<w:r>`)
		for j, part := range strings.Split(line, "\t") {
			if j > 0 {
				content.WriteString(`<w:tab/>`)
			}
			if part != "" {
				fmt.Fprintf(&content, `<w:t xml:space="preserve">%s</w:t>`, esc(part))
			}
		}
		content.WriteString(`</w:r>`)
	}
	w.para(pPr{style: w.styles.code(), indent: c.indent}, content.String())
}

// rawXML inserts a raw `{=openxml}` block when it is well-formed.
func (w *writer) rawXML(s string) {
	s = strings.TrimSpace(s)
	if s == "" {
		return
	}
	probe := `<root xmlns:w="` + nsW + `" xmlns:r="` + nsR + `" xmlns:wp="` + nsWP + `" xmlns:a="` + nsA + `" xmlns:pic="` + nsPic + `">` + s + `</root>`
	dec := xml.NewDecoder(strings.NewReader(probe))
	for {
		if _, err := dec.Token(); err != nil {
			if err != io.EOF {
				return // not well-formed: skip rather than corrupt the document
			}
			break
		}
	}
	w.out.WriteString(w.lead)
	w.lead = ""
	w.out.WriteString(s)
}

func (w *writer) definitions(n *east.DefinitionList, c ctx) {
	for ch := n.FirstChild(); ch != nil; ch = ch.NextSibling() {
		switch ch.(type) {
		case *east.DefinitionTerm:
			var content bytes.Buffer
			w.inlines(&content, ch, runProps{bold: true}, c)
			pp := w.paraProps(c)
			pp.keepNext = true
			w.para(pp, content.String())
		case *east.DefinitionDescription:
			d := c
			d.indent += 720
			w.blocks(ch, d)
		default:
			w.block(ch, c)
		}
	}
}

// toc writes the table of contents: a heading and a TOC field whose result
// is pre-filled with the headings (without page numbers), which Word
// replaces when it updates the field on opening.
func (w *writer) toc() {
	title := "Contents"
	if strings.HasPrefix(strings.ToLower(w.opt.Lang), "de") {
		title = "Inhaltsverzeichnis"
	}
	w.para(pPr{style: w.styles.tocHeading()}, w.run(runProps{}, title))

	type entry struct {
		level int
		id    string
		text  string
	}
	var entries []entry
	// The contents list what follows their marker, of a section only its
	// title.
	marker := markdown.TOCMarker(w.doc.Root)
	listing := marker == nil
	_ = ast.Walk(w.doc.Root, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if n == marker && entering {
			listing = true
		}
		if h, ok := n.(*ast.Heading); ok && entering {
			if listing && h.Level <= 3 && markdown.HeadingID(h) != "" && (h.Level == 1 || !markdown.InSection(h) && !markdown.InVolume(h)) {
				entries = append(entries, entry{h.Level, markdown.HeadingID(h), markdown.PlainText(h, w.src)})
			}
			return ast.WalkSkipChildren, nil
		}
		return ast.WalkContinue, nil
	})
	begin := `<w:r><w:fldChar w:fldCharType="begin" w:dirty="true"/></w:r>` +
		`<w:r><w:instrText xml:space="preserve"> TOC \o "1-3" \h \z \u </w:instrText></w:r>` +
		`<w:r><w:fldChar w:fldCharType="separate"/></w:r>`
	end := `<w:r><w:fldChar w:fldCharType="end"/></w:r>`
	if len(entries) == 0 {
		w.para(pPr{}, begin+end)
		return
	}
	for i, e := range entries {
		var content string
		if i == 0 {
			content = begin
		}
		content += fmt.Sprintf(`<w:hyperlink w:anchor="%s" w:history="1">%s</w:hyperlink>`,
			esc(bookmarkName(e.id)), w.run(runProps{}, e.text))
		w.para(pPr{style: w.styles.toc(e.level)}, content)
	}
	w.para(pPr{}, end)
}
