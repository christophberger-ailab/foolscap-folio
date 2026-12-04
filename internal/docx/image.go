package docx

import (
	"bytes"
	"cmp"
	"fmt"
	"image"
	_ "image/gif"  // register decoders for image.DecodeConfig
	_ "image/jpeg" //
	_ "image/png"  //
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/yuin/goldmark/ast"

	"github.com/christophberger-ailab/foolscap-folio/internal/markdown"
	"github.com/christophberger-ailab/foolscap-folio/internal/mermaid"
	"github.com/christophberger-ailab/foolscap-folio/internal/svgimage"
)

// svgScale is how many pixels of the PNG an SVG becomes go to one of
// its own, so the picture stays sharp when printed.
const svgScale = 3

const (
	emuPerPx    = 9525 // 96 dpi
	emuPerTwip  = 635
	emuPerInch  = 914400
	emuPerCm    = 360000
	emuPerMm    = 36000
	emuPerPoint = 12700
)

// image writes an inline picture. An SVG is embedded as a PNG drawn from
// it; a local file that cannot be read gets the project's placeholder in
// its place, with a warning. Remote and undecodable pictures become their
// alternative text.
func (w *writer) image(buf *bytes.Buffer, n *ast.Image, rp runProps, c ctx) {
	alt := markdown.PlainText(n, w.src)
	placeholder := func() {
		if alt == "" {
			alt = "image"
		}
		ip := rp
		ip.italic = true
		buf.WriteString(w.run(ip, "["+alt+"]"))
	}
	dest := w.dest(n.Destination)
	lower := strings.ToLower(dest)
	if c.note || dest == "" || strings.Contains(lower, "://") || strings.HasPrefix(lower, "data:") {
		placeholder()
		return
	}
	data, err := os.ReadFile(w.imagePath(dest))
	svg := svgimage.IsSVG(dest)
	if err != nil {
		if w.opt.Warn != nil {
			w.opt.Warn("image %q not found; the placeholder stands in for it", dest)
		}
		data, svg = svgimage.Placeholder(w.opt.Root), true
	}
	if !w.picture(buf, data, svg, alt, filepath.Base(dest), markdown.AttrsOf(n), rp.em, w.room(c)) {
		placeholder() // SVG in disguise, WebP, ...
	}
}

// picture writes an inline picture of an image's data, an SVG drawn as a
// PNG, sized by its attributes, an em being em pt (0: the body text's), in
// room twips of width. It reports whether the data is a picture it can
// embed.
func (w *writer) picture(buf *bytes.Buffer, data []byte, svg bool, alt, name string, a markdown.Attrs, em float64, room int) bool {
	var svgW, svgH float64
	var err error
	if svg {
		if svgW, svgH, err = svgimage.Size(data); err == nil {
			data, err = svgimage.PNG(data, svgScale)
		}
		if err != nil {
			return false
		}
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width == 0 || cfg.Height == 0 {
		return false
	}
	ext := format // png, jpeg or gif
	w.imgTypes[ext] = "image/" + format

	natW, natH := int64(cfg.Width)*emuPerPx, int64(cfg.Height)*emuPerPx
	if svg { // the PNG is drawn larger than the SVG's own size
		natW, natH = int64(svgW*emuPerPx), int64(svgH*emuPerPx)
	}
	cx, cy := w.imageSize(a, em, room, natW, natH)
	w.drawID++
	media := fmt.Sprintf("folio-image%d.%s", w.drawID, ext)
	w.media = append(w.media, mediaFile{name: media, data: data})
	rid := fmt.Sprintf("rIdQmImg%d", w.drawID)
	w.rels = append(w.rels, relationship{rid, relImage, "media/" + media})

	fmt.Fprintf(buf, `<w:r><w:drawing><wp:inline distT="0" distB="0" distL="0" distR="0">`+
		`<wp:extent cx="%[1]d" cy="%[2]d"/><wp:docPr id="%[3]d" name="Picture %[3]d" descr="%[4]s"/>`+
		`<wp:cNvGraphicFramePr><a:graphicFrameLocks noChangeAspect="1"/></wp:cNvGraphicFramePr>`+
		`<a:graphic><a:graphicData uri="http://schemas.openxmlformats.org/drawingml/2006/picture">`+
		`<pic:pic><pic:nvPicPr><pic:cNvPr id="%[3]d" name="%[5]s" descr="%[4]s"/><pic:cNvPicPr/></pic:nvPicPr>`+
		`<pic:blipFill><a:blip r:embed="%[6]s"/><a:stretch><a:fillRect/></a:stretch></pic:blipFill>`+
		`<pic:spPr><a:xfrm><a:off x="0" y="0"/><a:ext cx="%[1]d" cy="%[2]d"/></a:xfrm>`+
		`<a:prstGeom prst="rect"><a:avLst/></a:prstGeom></pic:spPr></pic:pic>`+
		`</a:graphicData></a:graphic></wp:inline></w:drawing></w:r>`,
		cx, cy, w.drawID, esc(alt), esc(name), rid)
	return true
}

// imagePath resolves an image reference against the project root. A query
// or fragment and percent-escapes are tried only when the name as written
// is not a file.
func (w *writer) imagePath(dest string) string {
	cands := []string{dest}
	if i := strings.IndexAny(dest, "?#"); i >= 0 {
		cands = append(cands, dest[:i])
	}
	for _, c := range cands[:len(cands):len(cands)] {
		if u, err := url.PathUnescape(c); err == nil && u != c {
			cands = append(cands, u)
		}
	}
	for _, c := range cands {
		if _, err := os.Stat(w.join(c)); err == nil {
			return w.join(c)
		}
	}
	return w.join(dest)
}

func (w *writer) join(dest string) string {
	if strings.HasPrefix(dest, "/") && w.opt.Root == "" {
		return filepath.FromSlash(dest)
	}
	return filepath.Join(w.opt.Root, filepath.FromSlash(dest))
}

// imageSize applies the width and height (see markdown.Attrs.Style) to the
// natural size (in EMU), then max-width and max-height, keeping the aspect
// ratio, and shrinks the result to fit room twips of width and the text
// area's height, less room for a caption, as the PDF does. A percentage is
// one of that width or height.
func (w *writer) imageSize(a markdown.Attrs, emPt float64, room int, nw, nh int64) (int64, int64) {
	full := int64(room) * emuPerTwip
	maxH := int64(w.textH-captionRoom) * emuPerTwip
	em := int64(cmp.Or(emPt, w.styles.size(w.styles.normal()), 11) * emuPerPoint)
	width, okW := dimension(a.Style("width"), full, em)
	height, okH := dimension(a.Style("height"), maxH, em)
	cw, ch := nw, nh
	switch {
	case okW && okH:
		cw, ch = width, height
	case okW:
		cw, ch = width, nh*width/nw
	case okH:
		cw, ch = nw*height/nh, height
	}
	if mw, ok := dimension(a.Style("max-width"), full, em); ok {
		full = min(full, mw)
	}
	if mh, ok := dimension(a.Style("max-height"), maxH, em); ok {
		maxH = min(maxH, mh)
	}
	if cw > full || ch > maxH {
		if cw*maxH > ch*full { // the width is the tighter fit
			cw, ch = full, ch*full/cw
		} else {
			cw, ch = cw*maxH/ch, maxH
		}
	}
	return max(cw, 1), max(ch, 1)
}

// captionRoom is the height (in twips) a picture leaves on its page for a
// caption: 20 pt, as in the PDF.
const captionRoom = 400

// dimension parses 50%, 300px, 8cm, 3in, 20mm, 12pt, 2em or a bare number
// (pixels) to EMU; a percentage is relative to full, an em is em.
func dimension(v string, full, em int64) (int64, bool) {
	v = strings.ToLower(strings.TrimSpace(v))
	units := []struct {
		suffix string
		emu    float64
	}{{"%", float64(full) / 100}, {"px", emuPerPx}, {"cm", emuPerCm}, {"mm", emuPerMm}, {"in", emuPerInch}, {"pt", emuPerPoint}, {"em", float64(em)}, {"", emuPerPx}}
	for _, u := range units {
		if !strings.HasSuffix(v, u.suffix) {
			continue
		}
		f, err := strconv.ParseFloat(strings.TrimSpace(strings.TrimSuffix(v, u.suffix)), 64)
		if err != nil || f <= 0 {
			return 0, false
		}
		return int64(f * u.emu), true
	}
	return 0, false
}

// diagram writes a Mermaid diagram as a centred picture.
func (w *writer) diagram(n *markdown.Diagram, c ctx) {
	var buf bytes.Buffer
	svg, err := mermaid.Static(n.SVG)
	if err != nil || !w.picture(&buf, []byte(svg), true, "", "diagram.svg", markdown.Attrs{}, 0, w.room(c)) {
		if w.opt.Warn != nil {
			w.opt.Warn("a Mermaid diagram cannot be drawn; it is left out")
		}
		return
	}
	pp := w.paraProps(c)
	pp.jc = "center"
	w.para(pp, buf.String())
}
