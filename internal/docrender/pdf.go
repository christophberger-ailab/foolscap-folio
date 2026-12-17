package docrender

import (
	"context"
	"errors"
	"fmt"
	"image"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/signintech/gopdf"

	"github.com/christophberger-ailab/foolscap-folio/internal/svgimage"
)

const pageW, pageH, margin = 595.28, 841.89, 48.0

type pdfWriter struct {
	p        *gopdf.GoPdf
	y        float64
	page     int
	root     string
	headings []tocEntry
	ctx      context.Context
	fonts    fontSet
	colors   palette
	// sizes are the font sizes by role (see FontRoles) that replace the
	// defaults.
	sizes map[string]float64
	// trace, if set, receives each paragraph line as it is drawn (tests);
	// x is where the line starts.
	trace func([]piece)
	x     float64
	// center centers each line of a paragraph in its width.
	center bool
	// left and right bound the text column; inset keeps text clear of the
	// top and bottom page margins further, inside a callout box.
	left, right, inset float64
	// dry lays text out without drawing it or breaking pages, to measure.
	dry bool
	// warn receives the problems that do not stop the render; warned
	// keeps each from being reported more than once.
	warn   func(format string, args ...any)
	warned map[string]bool
	// rasters holds the PNGs drawn from SVG images, by the key fitImage
	// hands out for them.
	rasters map[string][]byte
	// noteBottom is where the last note on the page ends, so the next
	// one is set below it.
	noteBottom float64
	// volumes are the covers of the volumes still to come; covers are the
	// pages volume covers are drawn on, which have no page number or
	// footer.
	volumes []Cover
	covers  map[int]bool
}

// noteCol is the width of the column a draft's notes take from the text,
// right of it; noteSize is their font size.
const noteCol, noteSize = 130.0, 7.5

// markColor is the background of a draft's commented passages and todos,
// noteColor the color of the notes.
var markColor, noteColor = rgb{255, 232, 140}, rgb{120, 90, 0}

type tocEntry struct {
	title, id   string
	level, page int
	y           float64
}

// piece is a measured part of a line: text, or an inline image whose Image
// is the resolved path and height is its drawn height.
type piece struct {
	Run
	width, height float64
}

// PDF uses embedded Unicode fonts and measured, paginated text. It never invokes
// a typesetting process. Unsupported AST constructs are errors, not lost text.
func PDF(path string, doc *Document, o Options) error {
	return PDFContext(context.Background(), path, doc, o)
}

// PDFContext is PDF with cancellation: layout stops with an error once ctx
// is done. Callers that must not block indefinitely should additionally run
// it with a timeout of their own, since a call into gopdf cannot be
// interrupted (see RunPDF).
func PDFContext(ctx context.Context, path string, doc *Document, o Options) error {
	var bb []Block
	var err error
	if doc == nil && o.Markdown != nil {
		bb, err = FromMarkdown(o.Markdown)
	} else {
		bb, err = blocks(doc.Blocks, 0)
	}
	if err != nil {
		return err
	}
	return layoutPDF(ctx, path, bb, o)
}

// layoutPDF lays out the blocks, from whichever input they were read.
func layoutPDF(ctx context.Context, path string, bb []Block, o Options) error {
	fonts, err := loadFonts(o.Fonts)
	if err != nil {
		return err
	}
	p := &gopdf.GoPdf{}
	p.Start(gopdf.Config{PageSize: gopdf.Rect{W: pageW, H: pageH}})
	if err = fonts.register(p); err != nil {
		return err
	}
	w := &pdfWriter{p: p, root: o.Root, ctx: ctx, fonts: fonts, colors: newPalette(o.Colors), sizes: o.Sizes, left: margin, right: pageW - margin, warn: o.Warn,
		volumes: o.Volumes}
	if hasNotes(bb) {
		w.right -= noteCol
	}
	if o.Title != "" {
		p.SetInfo(gopdf.PdfInfo{Title: o.Title})
	}
	if !o.Cover.empty() {
		w.newPage()
		if err = w.cover(o.Cover); err != nil {
			return err
		}
	}
	// The preliminaries come before the contents, on pages of their own,
	// and are not listed in them.
	prelims, bb := splitTOC(bb)
	if len(prelims) > 0 {
		w.newPage()
		if err = w.body(prelims); err != nil {
			return err
		}
		w.headings = nil
	}
	// Reserve a measured contents section, then fill in its page numbers after
	// laying out the body. Long titles wrap without colliding with page numbers.
	entries := tocEntries(bb)
	tocStart, tocPages := 0, 0
	if o.TOC && len(entries) > 0 {
		w.newPage()
		tocStart = w.page
		if err = w.paragraph([]Run{{Text: tocTitle(o.Lang), Heading: true}}, 22, margin, pageW-2*margin); err != nil {
			return err
		}
		for i := range entries {
			e := &entries[i]
			runs, indent := []Run{{Text: e.title}}, float64(e.level-1)*12
			h, err := w.measureParagraph(runs, 10, pageW-2*margin-45-indent)
			if err != nil {
				return err
			}
			w.ensure(h)
			e.page, e.y = w.page, w.y
			// The link goes on while its page is the current one: gopdf
			// adds links to the last page added, whatever SetPage says.
			p.AddInternalLink(tocAnchor(e.id, i), margin, e.y, pageW-2*margin, h)
			if err = w.paragraph(runs, 10, margin+indent, pageW-2*margin-45-indent); err != nil {
				return err
			}
		}
		tocPages = w.page - tocStart + 1
	}
	w.newPage()
	if err = w.body(bb); err != nil {
		return err
	}
	if len(w.volumes) > 0 {
		return fmt.Errorf("%d volume covers left over: more covers than volumes", len(w.volumes))
	}
	last := w.page
	if tocPages > 0 {
		// Fill numbers at the positions recorded during the actual text layout.
		for i, heading := range w.headings[:min(len(w.headings), len(entries))] {
			e := entries[i]
			if err = p.SetPage(e.page); err != nil {
				return err
			}
			if err = p.SetFont(fonts["regular"].name, "", 10); err != nil {
				return err
			}
			p.SetXY(pageW-margin-25, e.y)
			if err = p.Cell(nil, fmt.Sprint(heading.page)); err != nil {
				return err
			}
		}
	}
	// Cover has neither header nor page number.
	first := 1
	if !o.Cover.empty() {
		first = 2
	}
	for page := first; page <= last; page++ {
		if w.covers[page] {
			continue
		}
		if err = p.SetPage(page); err != nil {
			return err
		}
		p.SetFont(fonts["regular"].name, "", 9)
		n := fmt.Sprint(page)
		nw, err := p.MeasureTextWidth(n)
		if err != nil {
			return err
		}
		p.SetXY(pageNumberX(page, nw), pageH-28)
		if err = p.Cell(nil, n); err != nil {
			return err
		}
	}
	if o.Footer != nil {
		footer, err := FromMarkdown(o.Footer)
		if err != nil {
			return fmt.Errorf("footer: %w", err)
		}
		if err = w.footer(footer, first, last); err != nil {
			return err
		}
	}
	return p.WritePdf(path)
}

// pageNumberX is where the number of page, width wide, starts: at the
// outer edge, the right of an odd page and the left of an even one.
func pageNumberX(page int, width float64) float64 {
	if page%2 == 0 {
		return margin
	}
	return pageW - margin - width
}

// footer draws the page footer's paragraphs on the pages first to last,
// in the bottom margin, centered and clear of the page number on either
// side.
func (w *pdfWriter) footer(bb []Block, first, last int) error {
	const size, clear = 8.5, 40.0
	inset := w.inset
	defer func() { w.inset, w.center = inset, false }()
	w.inset = -pageH // the footer never breaks the page
	w.center = true
	for page := first; page <= last; page++ {
		if w.covers[page] {
			continue
		}
		if err := w.p.SetPage(page); err != nil {
			return err
		}
		w.y = pageH - 31
		for _, b := range bb {
			if len(b.Runs) == 0 {
				continue
			}
			if err := w.paragraph(b.Runs, size, margin+clear, pageW-2*(margin+clear)); err != nil {
				return err
			}
		}
	}
	return nil
}

// splitTOC separates the blocks before the contents marker from those
// after it. Without a marker there are no preliminaries.
func splitTOC(bb []Block) (prelims, rest []Block) {
	for i, b := range bb {
		if b.TOC {
			return bb[:i], bb[i+1:]
		}
	}
	return nil, bb
}

// inTOC reports whether the contents list the heading b: one of the first
// three levels, but of a section only its title.
func inTOC(b Block) bool {
	return b.Level > 0 && b.Level <= 3 && (!b.Section || b.Level == 1) && strings.TrimSpace(text(b.Runs)) != ""
}

// tocAnchor is the anchor the n-th entry of the contents links to: its
// heading's ID, or one of folio's own for a heading without.
func tocAnchor(id string, n int) string {
	if id != "" {
		return id
	}
	return fmt.Sprintf("folio-toc-%d", n)
}

// tocEntries lists the headings of bb, callouts included, that the
// contents list.
func tocEntries(bb []Block) []tocEntry {
	var entries []tocEntry
	for _, b := range bb {
		if b.Callout != nil {
			entries = append(entries, tocEntries(b.Callout.Title)...)
			entries = append(entries, tocEntries(b.Callout.Body)...)
		}
		if inTOC(b) {
			entries = append(entries, tocEntry{title: text(b.Runs), id: b.ID, level: b.Level})
		}
	}
	return entries
}

func (w *pdfWriter) newPage() {
	w.p.AddPage()
	// gopdf creates a page's content only when something is drawn, and
	// SetPage counts content, not pages: one page left blank would shift
	// every later page number, and fail on the last. An empty save/restore
	// makes each page addressable whatever is drawn on it.
	w.p.SaveGraphicsState()
	w.p.RestoreGraphicsState()
	w.page++
	w.y = w.top()
	w.noteBottom = 0
}
func (w *pdfWriter) ensure(h float64) {
	if !w.dry && w.y+h > w.bottom() {
		w.newPage()
	}
}

// volumeCover draws the next volume's cover, if there is one left, on the
// page the volume's title would open, and opens the title a page after it.
func (w *pdfWriter) volumeCover() error {
	if len(w.volumes) == 0 {
		return nil
	}
	c := w.volumes[0]
	w.volumes = w.volumes[1:]
	if w.covers == nil {
		w.covers = map[int]bool{}
	}
	w.covers[w.page] = true
	if err := w.cover(c); err != nil {
		return err
	}
	w.newPage()
	return nil
}

// top and bottom bound the text on a page.
func (w *pdfWriter) top() float64    { return margin + w.inset }
func (w *pdfWriter) bottom() float64 { return pageH - margin - w.inset }

// body lays out blocks in the text column.
func (w *pdfWriter) body(bb []Block) error {
	p := w.p
	for _, b := range bb {
		if err := w.checkDeadline(); err != nil {
			return err
		}
		if b.Break {
			// Like LaTeX's \newpage, a break on a page that holds nothing yet
			// does not add a blank page.
			if w.y > w.top() {
				w.newPage()
			}
			continue
		}
		if b.Bookmark {
			if err := w.bookmark(); err != nil {
				return err
			}
			continue
		}
		if b.Callout != nil {
			if err := w.callout(b); err != nil {
				return err
			}
			continue
		}
		if len(b.Rows) > 0 {
			if err := w.table(b); err != nil {
				return err
			}
			continue
		}
		size := 11.0
		left := w.left + float64(b.Indent)*15
		if b.Level > 0 {
			size = w.headingSize(b)
			role := fmt.Sprintf("h%d", min(b.Level, 6))
			if b.Section {
				role = "section-" + role
				// A section's title opens a page, as a book's part does.
				if b.Level == 1 && w.y > w.top() {
					w.newPage()
				}
			}
			if b.Volume && b.Level == 1 {
				if err := w.volumeCover(); err != nil {
					return err
				}
			}
			w.y += 12
			w.ensure(size * 2.8)
			p.SetXY(left, w.y)
			if inTOC(b) {
				p.SetAnchor(tocAnchor(b.ID, len(w.headings)))
				w.headings = append(w.headings, tocEntry{title: text(b.Runs), id: b.ID, level: b.Level, page: w.page})
			} else if b.ID != "" {
				p.SetAnchor(b.ID)
			}
			p.AddOutline(text(b.Runs))
			for i := range b.Runs {
				b.Runs[i].Heading, b.Runs[i].Role = true, role
			}
		}
		if b.Code {
			size = 9
		}
		if b.Level == 0 && b.ID != "" {
			p.SetXY(left, w.y)
			p.SetAnchor(b.ID)
		}
		if err := w.paragraph(b.Runs, size, left, w.right-left); err != nil {
			return err
		}
	}
	return nil
}

// sectionScale is how much larger than a chapter's title a section's is,
// unless the brand sets its size.
const sectionScale = 4.0 / 3

// headingSize is the font size of the heading b: the brand's for its role
// (see FontRoles), else the default for its level, a section's title
// larger than a chapter's and a volume's larger still.
func (w *pdfWriter) headingSize(b Block) float64 {
	role := fmt.Sprintf("h%d", min(b.Level, 6))
	size := math.Max(12, 23-float64(b.Level)*2)
	if s := w.sizes[role]; s > 0 {
		size = s
	}
	if b.Section && b.Level == 1 {
		size *= sectionScale
	}
	if s := w.sizes["section-"+role]; b.Section && s > 0 {
		size = s
	}
	if b.Volume && b.Level == 1 {
		size *= sectionScale
	}
	return size
}

const (
	calloutPad = 6.0
	calloutBar = 3.0
)

// callout draws a box around a callout, in its border color with a thick
// left bar like Quarto's, so that it is clear where the callout ends. The
// title sits on the shaded header and stays on the page of the body's
// first lines. A body that runs over pages keeps its sides open there.
// Without a title, a fill shades the body: drawn after it, as only then is
// its height known, multiplied over it so that its text stays on top.
func (w *pdfWriter) callout(b Block) error {
	c := b.Callout
	left, right := w.left+float64(b.Indent)*15, w.right
	oldLeft, oldRight, oldInset := w.left, w.right, w.inset
	defer func() { w.left, w.right, w.inset = oldLeft, oldRight, oldInset }()
	w.left, w.right = left+calloutBar+calloutPad, right-calloutPad
	headerH := 0.0
	if len(c.Title) > 0 {
		for i, t := range c.Title {
			h, err := w.measureParagraph(t.Runs, 11, w.right-w.left)
			if err != nil {
				return err
			}
			if i > 0 {
				h += 7
			}
			headerH += h
		}
		// The header pads its text evenly.
		headerH += 2 * calloutPad
	}
	w.y += 3
	w.ensure(headerH + 2*calloutPad + 11*1.35)
	top, first := w.y, w.page
	if headerH > 0 {
		w.p.SetFillColor(c.Fill[0], c.Fill[1], c.Fill[2])
		w.p.RectFromUpperLeftWithStyle(left, top, right-left, headerH, "F")
		w.y += calloutPad
		for _, t := range c.Title {
			if err := w.paragraph(t.Runs, 11, w.left, w.right-w.left); err != nil {
				return err
			}
		}
		w.y = top + headerH
	}
	w.y += calloutPad
	w.inset = calloutPad
	if err := w.body(c.Body); err != nil {
		return err
	}
	// The last block's spacing below closes the box.
	end, last := w.y, w.page
	for page := first; page <= last; page++ {
		if w.covers[page] {
			continue
		}
		if err := w.p.SetPage(page); err != nil {
			return err
		}
		y0, y1 := margin, pageH-margin
		if page == first {
			y0 = top
		}
		if page == last {
			y1 = end
		}
		if c.HasFill && headerH == 0 {
			w.p.SetFillColor(c.Fill[0], c.Fill[1], c.Fill[2])
			if err := w.p.RectFromUpperLeftWithOpts(gopdf.DrawableRectOptions{
				X: left, Y: y0, Rect: gopdf.Rect{W: right - left, H: y1 - y0}, PaintStyle: gopdf.FillPaintStyle,
				// gopdf drops a transparency of alpha 1, blend mode and all.
				Transparency: &gopdf.Transparency{Alpha: .999, BlendModeType: gopdf.Multiply},
			}); err != nil {
				return err
			}
		}
		w.p.SetStrokeColor(c.Border[0], c.Border[1], c.Border[2])
		w.p.SetLineWidth(.5)
		if page == first {
			w.p.Line(left, y0, right, y0)
		}
		if page == last {
			w.p.Line(left, y1, right, y1)
		}
		w.p.Line(right, y0, right, y1)
		w.p.SetFillColor(c.Border[0], c.Border[1], c.Border[2])
		w.p.RectFromUpperLeftWithStyle(left, y0, calloutBar, y1-y0, "F")
	}
	w.y = end + 7
	return nil
}

// fontRole returns the role of r's font in FontRoles.
func fontRole(r Run) string {
	f := "regular"
	if r.Role != "" && !r.Code {
		return r.Role
	}
	if r.Heading {
		f = "heading"
	} else if r.Bold && r.Italic {
		f = "bolditalic"
	} else if r.Bold {
		f = "bold"
	} else if r.Italic {
		f = "italic"
	}
	if r.Code {
		f = "mono"
	}
	return f
}

// measure returns the width of r.Text in r's font, with emoji in the emoji
// font.
func (w *pdfWriter) measure(r Run, size float64) (float64, error) {
	width := 0.0
	for _, s := range w.fonts.segments(r.Text, fontRole(r)) {
		if s.font.layers != nil {
			for _, c := range s.text {
				a, err := s.font.advance(c)
				if err != nil {
					return 0, err
				}
				width += a * size
			}
			continue
		}
		if err := w.p.SetFont(s.font.name, "", size); err != nil {
			return 0, err
		}
		sw, err := w.p.MeasureTextWidth(s.text)
		if err != nil {
			return 0, err
		}
		width += sw
	}
	return width, nil
}

// ascent is the distance from the top of a line of r to its baseline.
func (w *pdfWriter) ascent(r Run, size float64) float64 {
	return w.fonts[fontRole(r)].ascent * size
}

// draw writes r.Text with its baseline at x, baseline like measure lays it
// out. Faces differ in ascent, so each segment is placed by its own. The
// caller sets the text color; emoji are pictures in their own colors.
func (w *pdfWriter) draw(r Run, size, x, baseline float64) error {
	for _, s := range w.fonts.segments(r.Text, fontRole(r)) {
		if s.font.layers != nil {
			for _, c := range s.text {
				a, err := s.font.advance(c)
				if err != nil {
					return err
				}
				key, err := w.emoji(c)
				if err != nil {
					return err
				}
				f := s.font
				if err = w.drawImage(key, x, baseline-f.ascent*size, a*size, (f.ascent+f.descent)*size); err != nil {
					return err
				}
				x += a * size
			}
			continue
		}
		if err := w.p.SetFont(s.font.name, "", size); err != nil {
			return err
		}
		sw, err := w.p.MeasureTextWidth(s.text)
		if err != nil {
			return err
		}
		w.p.SetXY(x, baseline-s.font.ascent*size)
		if err = w.p.Cell(nil, s.text); err != nil {
			return err
		}
		x += sw
	}
	return nil
}

// measureParagraph returns the height paragraph takes to lay out runs,
// less the 7pt it leaves below, without drawing them.
func (w *pdfWriter) measureParagraph(runs []Run, size, width float64) (float64, error) {
	y, dry := w.y, w.dry
	defer func() { w.y, w.dry = y, dry }()
	w.dry = true
	err := w.paragraph(runs, size, w.left, width)
	return w.y - y - 7, err
}

func (w *pdfWriter) paragraph(runs []Run, size, left, width float64) error {
	var line []piece
	used := 0.0
	lh := size * 1.35
	// The baseline sits below the line's top by the largest ascent among
	// the paragraph's faces, so that runs in different faces share it.
	ascent := 0.0
	for _, r := range runs {
		if r.Image == "" {
			ascent = max(ascent, w.ascent(r, size))
		}
	}
	if ascent == 0 {
		ascent = w.ascent(Run{}, size)
	}
	flush := func() error {
		if len(line) == 0 {
			return nil
		}
		// Inline images sit on the baseline; a tall one makes its line
		// taller above the baseline.
		above := ascent
		for _, s := range line {
			above = max(above, s.height)
		}
		lineH := above + lh - ascent
		w.ensure(lineH)
		w.x = left
		if w.center {
			w.x += (width - used) / 2
		}
		if w.trace != nil && !w.dry {
			w.trace(line)
		}
		x := w.x
		for _, s := range line {
			if w.dry {
				break
			}
			y, h := w.y+above-ascent, lh
			if s.Note != "" {
				if err := w.note(s.Note, y); err != nil {
					return err
				}
				continue
			}
			if s.Mark || s.Background != "" {
				c := markColor
				if !s.Mark {
					c = parse(s.Background, markColor)
				}
				w.p.SetFillColor(c[0], c[1], c[2])
				w.p.RectFromUpperLeftWithStyle(x, y-1, s.width, size*1.25, "F")
			}
			if s.Image != "" {
				y, h = w.y+above-s.height, s.height
				if err := w.drawImage(s.Image, x, y, s.width, s.height); err != nil {
					return err
				}
			} else {
				c := w.colors.of(s.Run)
				w.p.SetTextColor(c[0], c[1], c[2])
				if err := w.draw(s.Run, size, x, w.y+above); err != nil {
					return err
				}
			}
			if strings.HasPrefix(s.Link, "#") {
				w.p.AddInternalLink(strings.TrimPrefix(s.Link, "#"), x, y, s.width, h)
			} else if s.Link != "" {
				w.p.AddExternalLink(s.Link, x, y, s.width, h)
			}
			x += s.width
		}
		w.y += lineH
		line = nil
		used = 0
		return nil
	}
	// A word may span runs: a quote mark, emphasis or a link that touches
	// the text beside it must not open a line break, so pieces collect in
	// word until a space or the end and are placed as one unit.
	var word []piece
	wordW := 0.0
	place := func() error {
		defer func() { word, wordW = nil, 0 }()
		if len(word) == 0 {
			return nil
		}
		if used+wordW > width && len(line) > 0 {
			if err := flush(); err != nil {
				return err
			}
		}
		if wordW <= width {
			line = append(line, word...)
			used += wordW
			return nil
		}
		// Oversized words are split by rune, so long URLs and identifiers
		// cannot escape the page.
		for _, p := range word {
			if p.Image != "" || p.Note != "" {
				if used+p.width > width && len(line) > 0 {
					if err := flush(); err != nil {
						return err
					}
				}
				line = append(line, p)
				used += p.width
				continue
			}
			for _, c := range p.Text {
				s := p.Run
				s.Text = string(c)
				cw, err := w.measure(s, size)
				if err != nil {
					return err
				}
				if used+cw > width && len(line) > 0 {
					if err = flush(); err != nil {
						return err
					}
				}
				line = append(line, piece{Run: s, width: cw})
				used += cw
			}
		}
		return nil
	}
	// An image alone in its paragraph is a picture of its own; images among
	// text flow with it, like a word.
	alone := soleImage(runs)
	for _, r := range runs {
		if r.Note != "" {
			word = append(word, piece{Run: r})
			continue
		}
		if r.Image != "" && !alone {
			path, iw, ih, err := w.fitImage(r, size, width)
			if err != nil {
				return err
			}
			s := r
			s.Image = path
			word = append(word, piece{Run: s, width: iw, height: ih})
			wordW += iw
			continue
		}
		if r.Image != "" {
			if err := place(); err != nil {
				return err
			}
			if err := flush(); err != nil {
				return err
			}
			path, iw, ih, err := w.fitImage(r, size, width)
			if err != nil {
				return err
			}
			// The caption stays whole on the image's page.
			capSize, need := size*0.9, ih+10
			caption := []Run{{Text: r.Caption, Italic: true}}
			if r.Caption != "" {
				capH, err := w.measureParagraph(caption, capSize, width)
				if err != nil {
					return err
				}
				need = ih + 4 + capH
			}
			w.ensure(need)
			if !w.dry {
				if err = w.drawImage(path, left, w.y, iw, ih); err != nil {
					return err
				}
			}
			if r.Caption == "" {
				w.y += ih + 10
				continue
			}
			w.y += ih + 4
			if err = w.paragraph(caption, capSize, left, width); err != nil {
				return err
			}
			continue
		}
		var text strings.Builder
		addText := func() error {
			if text.Len() == 0 {
				return nil
			}
			s := r
			s.Text = text.String()
			text.Reset()
			tw, err := w.measure(s, size)
			if err != nil {
				return err
			}
			word = append(word, piece{Run: s, width: tw})
			wordW += tw
			return nil
		}
		// Spaces and explicit breaks are kept; leading spaces are dropped.
		for _, c := range r.Text {
			if !breaks(c) {
				text.WriteRune(c)
				continue
			}
			if err := addText(); err != nil {
				return err
			}
			if err := place(); err != nil {
				return err
			}
			if c == '\n' {
				if len(line) == 0 {
					w.ensure(lh)
					w.y += lh
				} else if err := flush(); err != nil {
					return err
				}
				continue
			}
			if len(line) == 0 {
				continue
			}
			s := r
			s.Text = string(c)
			tw, err := w.measure(s, size)
			if err != nil {
				return err
			}
			if used+tw > width {
				if err = flush(); err != nil {
					return err
				}
				continue
			}
			line = append(line, piece{Run: s, width: tw})
			used += tw
		}
		if err := addText(); err != nil {
			return err
		}
	}
	if err := place(); err != nil {
		return err
	}
	if err := flush(); err != nil {
		return err
	}
	w.y += 7
	return nil
}

// soleImage reports whether runs hold one image and otherwise only blank
// text.
func soleImage(runs []Run) bool {
	images := 0
	for _, r := range runs {
		if r.Image != "" {
			images++
		} else if strings.TrimSpace(r.Text) != "" {
			return false
		}
	}
	return images == 1
}

// cellItem is one laid-out piece of a table cell: a wrapped text line or
// an image, with the vertical space it takes.
type cellItem struct {
	text, image string
	w, h        float64
}

func (w *pdfWriter) table(b Block) error {
	n := len(b.Rows[0])
	if n == 0 {
		return nil
	}
	width := w.right - w.left
	widths := make([]float64, n)
	sum := 0.0
	for _, v := range b.Widths {
		sum += v
	}
	for i := range widths {
		widths[i] = width / float64(n)
		if sum > 0 && i < len(b.Widths) && b.Widths[i] > 0 {
			widths[i] = width * b.Widths[i] / sum
		}
	}
	// Pandoc derives relative widths from the dashes of a pipe table, which
	// can leave a column (typically "Nr.") narrower than a single glyph.
	// Every column must at least hold its widest character plus padding.
	minimums := make([]float64, n)
	for rowIndex, row := range b.Rows {
		if len(row) != n {
			return fmt.Errorf("inconsistent PDF table column count")
		}
		for i, cell := range row {
			g, err := w.widestRune(text(cell), Run{Bold: rowIndex == 0}, 9)
			if err != nil {
				return err
			}
			minimums[i] = max(minimums[i], g+2*cellPadding)
		}
	}
	widths = enforceMinimums(widths, minimums)
	for rowIndex, row := range b.Rows {
		if err := w.checkDeadline(); err != nil {
			return err
		}
		items := make([][]cellItem, n)
		rowH := 0.0
		hasImage := false
		for i, cell := range row {
			if len(cell) == 0 {
				cell = Cell{{}}
			}
			for _, r := range cell {
				if r.Image != "" {
					path, iw, ih, err := w.fitImage(r, 9, widths[i]-2*cellPadding)
					if err != nil {
						return err
					}
					items[i] = append(items[i], cellItem{image: path, w: iw, h: ih + 4})
					hasImage = true
					continue
				}
				for _, part := range strings.Split(r.Text, "\n") {
					if part == "" {
						items[i] = append(items[i], cellItem{h: 12})
						continue
					}
					ll, err := w.wrap(part, Run{Bold: rowIndex == 0}, 9, widths[i]-2*cellPadding)
					if err != nil {
						return err
					}
					for _, l := range ll {
						items[i] = append(items[i], cellItem{text: l, h: 12})
					}
				}
			}
			total := 0.0
			for _, it := range items[i] {
				total += it.h
			}
			rowH = max(rowH, total)
		}
		// A row with an image moves to the next page whole when it fits
		// there; text-only rows split across pages as before.
		if hasImage && w.y+rowH+8 > w.bottom() && rowH+8 <= w.bottom()-w.top() {
			w.newPage()
		}
		// Split tall rows across pages rather than clipping their contents.
		next := make([]int, n)
		for {
			w.ensure(22)
			avail := w.bottom() - w.y - 8
			take := make([]int, n)
			used := 0.0
			pending := false
			for i := range items {
				h := 0.0
				for next[i]+take[i] < len(items[i]) && h+items[i][next[i]+take[i]].h <= avail {
					h += items[i][next[i]+take[i]].h
					take[i]++
				}
				// Nothing fits even on an empty page: draw one item anyway
				// so the layout always progresses.
				if take[i] == 0 && next[i] < len(items[i]) && w.y == w.top() {
					h = items[i][next[i]].h
					take[i] = 1
				}
				used = max(used, h)
				pending = pending || next[i]+take[i] < len(items[i])
			}
			if used == 0 {
				if !pending {
					break
				}
				w.newPage()
				continue
			}
			h := used + 8
			x := w.left
			for i := range items {
				w.p.SetStrokeColor(175, 185, 195)
				w.p.SetLineWidth(.4)
				w.p.RectFromUpperLeftWithStyle(x, w.y, widths[i], h, "D")
				y := w.y + 4
				for _, it := range items[i][next[i] : next[i]+take[i]] {
					switch {
					case it.image != "":
						if err := w.drawImage(it.image, x+cellPadding, y, it.w, it.h-4); err != nil {
							return err
						}
					case it.text != "":
						r := Run{Text: it.text, Bold: rowIndex == 0}
						c := w.colors.of(r)
						w.p.SetTextColor(c[0], c[1], c[2])
						if err := w.draw(r, 9, x+5, y+w.ascent(r, 9)); err != nil {
							return err
						}
					}
					y += it.h
				}
				next[i] += take[i]
				x += widths[i]
			}
			w.y += h
			if !pending {
				break
			}
			w.newPage()
		}
	}
	w.y += 10
	return nil
}

// fitImage resolves an image run and scales it to the available width and
// page height, honouring explicit width and height attributes. With only one
// of them the other follows the aspect ratio; with both the image takes
// exactly that size, unless it must shrink to fit, as it must to keep to
// max-width and max-height (issue #219). An em is the font size of
// the surrounding text. The key it returns is what drawImage draws.
//
// An image that is not there gets the project's placeholder in its place,
// with a warning; an SVG is drawn as a PNG made from it.
func (w *pdfWriter) fitImage(r Run, size, width float64) (key string, iw, ih float64, err error) {
	var cw, ch float64
	if r.SVG != "" {
		key = r.Image
		cw, ch, err = w.raster(key, []byte(r.SVG))
	} else if key, err = resource(w.root, r.Image); err != nil {
		return "", 0, 0, err
	} else if info, statErr := os.Stat(key); statErr != nil || !info.Mode().IsRegular() {
		if !w.warned[r.Image] && w.warn != nil {
			w.warn("image %q not found; the placeholder stands in for it", r.Image)
		}
		if w.warned == nil {
			w.warned = map[string]bool{}
		}
		w.warned[r.Image] = true
		key = filepath.Join(w.root, filepath.FromSlash(svgimage.PlaceholderPath))
		cw, ch, err = w.raster(key, svgimage.Placeholder(w.root))
	} else if svgimage.IsSVG(key) {
		var data []byte
		if data, err = os.ReadFile(key); err == nil {
			cw, ch, err = w.raster(key, data)
		}
	} else {
		var c image.Config
		c, err = imageSize(key)
		cw, ch = float64(c.Width), float64(c.Height)
	}
	if err != nil {
		return "", 0, 0, fmt.Errorf("image %s: %w", r.Image, err)
	}
	maxH := w.bottom() - w.top() - 20
	dw, dh := imageLength(r.ImageWidth, size, width), imageLength(r.ImageHeight, size, maxH)
	switch {
	case dw > 0 && dh > 0:
		iw, ih = dw, dh
	case dw > 0:
		iw, ih = dw, ch*dw/cw
	case dh > 0:
		iw, ih = cw*dh/ch, dh
	default:
		iw, ih = cw*0.75, ch*0.75
	}
	if mw := imageLength(r.ImageMaxWidth, size, width); mw > 0 {
		width = math.Min(width, mw)
	}
	if mh := imageLength(r.ImageMaxHeight, size, maxH); mh > 0 {
		maxH = math.Min(maxH, mh)
	}
	if scale := math.Min(width/iw, maxH/ih); scale < 1 {
		iw, ih = iw*scale, ih*scale
	}
	return key, iw, ih, nil
}

// svgScale is how many pixels of the PNG drawn from an SVG go to one of
// its own, so the picture stays sharp when printed.
const svgScale = 4

// raster makes the PNG of an SVG image, once per key, and returns the
// SVG's own size in pixels.
func (w *pdfWriter) raster(key string, data []byte) (cw, ch float64, err error) {
	if cw, ch, err = svgimage.Size(data); err != nil {
		return 0, 0, err
	}
	if _, ok := w.rasters[key]; ok {
		return cw, ch, nil
	}
	b, err := svgimage.PNG(data, svgScale)
	if err != nil {
		return 0, 0, err
	}
	if w.rasters == nil {
		w.rasters = map[string][]byte{}
	}
	w.rasters[key] = b
	return cw, ch, nil
}

// drawImage draws the image fitImage handed out key for.
func (w *pdfWriter) drawImage(key string, x, y, iw, ih float64) error {
	rect := &gopdf.Rect{W: iw, H: ih}
	b, ok := w.rasters[key]
	if !ok {
		return w.p.Image(key, x, y, rect)
	}
	h, err := gopdf.ImageHolderByBytes(b)
	if err != nil {
		return err
	}
	return w.p.ImageByHolder(h, x, y, rect)
}

// imageLength converts a Pandoc image dimension to points. A bare number
// is pixels, as in Pandoc; percentages are of available.
func imageLength(value string, em, available float64) float64 {
	for _, unit := range []struct {
		suffix string
		factor float64
	}{{"cm", 72 / 2.54}, {"mm", 72 / 25.4}, {"in", 72}, {"pt", 1}, {"px", .75}, {"em", em}, {"%", available / 100}} {
		if strings.HasSuffix(value, unit.suffix) {
			n, err := strconv.ParseFloat(strings.TrimSuffix(value, unit.suffix), 64)
			if err == nil {
				return n * unit.factor
			}
			return 0
		}
	}
	if n, err := strconv.ParseFloat(value, 64); err == nil {
		return n * .75
	}
	return 0
}

const cellPadding = 5.0

// checkDeadline lets a cancelled or timed-out render stop between layout
// steps instead of running on unobserved.
func (w *pdfWriter) checkDeadline() error {
	if w.ctx == nil {
		return nil
	}
	if err := w.ctx.Err(); err != nil {
		return fmt.Errorf("PDF layout aborted: %w", err)
	}
	return nil
}

// widestRune measures the widest single character of s in r's font.
func (w *pdfWriter) widestRune(s string, r Run, size float64) (float64, error) {
	widest := 0.0
	seen := map[rune]bool{}
	for _, c := range s {
		if seen[c] || unicode.IsSpace(c) {
			continue
		}
		seen[c] = true
		r.Text = string(c)
		cw, err := w.measure(r, size)
		if err != nil {
			return 0, err
		}
		widest = max(widest, cw)
	}
	return widest, nil
}

// wrap word-wraps text in r's font. Words wider than the width are broken
// by character, and a character wider than the width gets a line of its
// own, so wrapping always progresses. (gopdf's SplitTextWithWordWrap
// v0.38.1 loops forever on such a character, and it knows no emoji font.)
func (w *pdfWriter) wrap(text string, r Run, size, width float64) ([]string, error) {
	var lines []string
	var line strings.Builder
	used := 0.0
	measure := func(s string) (float64, error) {
		r.Text = s
		return w.measure(r, size)
	}
	push := func() {
		lines = append(lines, line.String())
		line.Reset()
		used = 0
	}
	space, err := measure(" ")
	if err != nil {
		return nil, err
	}
	for _, word := range strings.FieldsFunc(text, breaks) {
		ww, err := measure(word)
		if err != nil {
			return nil, err
		}
		if line.Len() > 0 && used+space+ww <= width {
			line.WriteString(" " + word)
			used += space + ww
			continue
		}
		if line.Len() > 0 {
			push()
		}
		if ww <= width {
			line.WriteString(word)
			used = ww
			continue
		}
		for _, c := range word {
			cw, err := measure(string(c))
			if err != nil {
				return nil, err
			}
			if line.Len() > 0 && used+cw > width {
				push()
			}
			line.WriteRune(c)
			used += cw
		}
	}
	if line.Len() > 0 {
		push()
	}
	return lines, nil
}

// breaks reports whether a line may break at c: at white space, but not
// at a non-breaking space.
func breaks(c rune) bool {
	return unicode.IsSpace(c) && c != '\u00a0' && c != '\u2007' && c != '\u202f'
}

// enforceMinimums raises every column to its minimum and takes the
// difference from the columns with room to spare, in proportion to that
// room. The total width is preserved; if the minimums alone exceed it, the
// columns get their minimums scaled down to fit (wrap still terminates).
func enforceMinimums(widths, minimums []float64) []float64 {
	total, need := 0.0, 0.0
	for i := range widths {
		total += widths[i]
		need += minimums[i]
	}
	out := make([]float64, len(widths))
	if need >= total {
		for i := range out {
			out[i] = total * minimums[i] / need
		}
		return out
	}
	deficit, spare := 0.0, 0.0
	for i := range widths {
		if widths[i] < minimums[i] {
			deficit += minimums[i] - widths[i]
		} else {
			spare += widths[i] - minimums[i]
		}
	}
	for i := range widths {
		switch {
		case widths[i] < minimums[i]:
			out[i] = minimums[i]
		case deficit > 0:
			out[i] = widths[i] - deficit*(widths[i]-minimums[i])/spare
		default:
			out[i] = widths[i]
		}
	}
	return out
}

// ErrPDFTimeout reports a PDF layout that did not finish in time.
var ErrPDFTimeout = errors.New("PDF rendering timed out")

// RunPDF renders like PDFContext but guarantees to return within timeout
// (if > 0). Cooperative cancellation stops folio's own layout loops; should a
// library call hang regardless, the render goroutine is abandoned and the
// caller gets ErrPDFTimeout instead of blocking forever.
func RunPDF(ctx context.Context, timeout time.Duration, path string, doc *Document, o Options) error {
	if timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, timeout)
		defer cancel()
	}
	done := make(chan error, 1)
	go func() { done <- PDFContext(ctx, path, doc, o) }()
	select {
	case err := <-done:
		if errors.Is(err, context.DeadlineExceeded) {
			return fmt.Errorf("%w after %s", ErrPDFTimeout, timeout)
		}
		return err
	case <-ctx.Done():
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return fmt.Errorf("%w after %s (layout did not respond; a table or text may be unwrappable)", ErrPDFTimeout, timeout)
		}
		return ctx.Err()
	}
}

// hasNotes reports whether any of the blocks holds a note.
func hasNotes(bb []Block) bool {
	for _, b := range bb {
		for _, r := range b.Runs {
			if r.Note != "" {
				return true
			}
		}
		for _, row := range b.Rows {
			for _, c := range row {
				if hasNotes([]Block{{Runs: c}}) {
					return true
				}
			}
		}
		if c := b.Callout; c != nil && (hasNotes(c.Title) || hasNotes(c.Body)) {
			return true
		}
	}
	return false
}

// bookmarkSize is the font size of a bookmarked page's 🔖.
const bookmarkSize = 18.0

// bookmark sets 🔖 in the top margin of the current page, its right edge
// at the right margin, where it marks the page without taking room from
// the text.
func (w *pdfWriter) bookmark() error {
	if w.dry {
		return nil
	}
	r := Run{Text: "🔖"}
	width, err := w.measure(r, bookmarkSize)
	if err != nil {
		return err
	}
	w.p.SetTextColor(noteColor[0], noteColor[1], noteColor[2])
	return w.draw(r, bookmarkSize, pageW-margin-width, margin-bookmarkSize/2)
}

// note sets a note in the column right of the text, from y down or below
// the note before it, with a bar left of it.
func (w *pdfWriter) note(text string, y float64) error {
	x := pageW - margin - noteCol + 12
	width := noteCol - 16
	y = max(y, w.noteBottom)
	r := Run{}
	lh := noteSize * 1.3
	var lines []string
	for _, para := range strings.Split(text, "\n") {
		ll, err := w.wrap(para, r, noteSize, width)
		if err != nil {
			return err
		}
		lines = append(lines, ll...)
	}
	w.p.SetFillColor(markColor[0], markColor[1], markColor[2])
	w.p.RectFromUpperLeftWithStyle(x-6, y, 2, float64(len(lines))*lh, "F")
	w.p.SetTextColor(noteColor[0], noteColor[1], noteColor[2])
	for i, l := range lines {
		r.Text = l
		if err := w.draw(r, noteSize, x, y+float64(i)*lh+w.ascent(r, noteSize)); err != nil {
			return err
		}
	}
	w.noteBottom = y + float64(len(lines))*lh + 4
	return nil
}
