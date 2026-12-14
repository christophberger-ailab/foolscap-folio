package docrender

import (
	"bytes"
	"compress/gzip"
	_ "embed"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"

	"golang.org/x/image/font"
	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"
	"golang.org/x/image/vector"
)

// twemoji is the Twemoji Mozilla color font (see fonts/Twemoji-LICENSE.md).
// Its emoji are layers of glyf outlines in the colors of its palette
// (COLR/CPAL version 0). gopdf cannot set such a font, so each emoji is
// drawn as a picture.
//
//go:embed fonts/Twemoji.ttf.gz
var twemoji []byte

// emojiPx is the size in pixels of an emoji's em in its picture, sharp
// enough for print at heading sizes.
const emojiPx = 128

// layer is one outline of a color glyph, in its color.
type layer struct {
	glyph sfnt.GlyphIndex
	color color.NRGBA
}

// emojiFace parses the embedded color font.
func emojiFace() (*face, error) {
	zr, err := gzip.NewReader(bytes.NewReader(twemoji))
	if err != nil {
		return nil, err
	}
	data, err := io.ReadAll(zr)
	if err != nil {
		return nil, err
	}
	s, err := sfnt.Parse(data)
	if err != nil {
		return nil, err
	}
	layers, err := colorLayers(data)
	if err != nil {
		return nil, err
	}
	var b sfnt.Buffer
	upem := fixed.I(int(s.UnitsPerEm()))
	m, err := s.Metrics(&b, upem, font.HintingNone)
	if err != nil {
		return nil, err
	}
	return &face{name: "emoji", data: data, sfnt: s, layers: layers,
		ascent: float64(m.Ascent) / float64(upem), descent: float64(m.Descent) / float64(upem)}, nil
}

// colorLayers reads the layers of each base glyph from the font's COLR
// table, in the colors of the first palette of its CPAL table.
func colorLayers(data []byte) (map[sfnt.GlyphIndex][]layer, error) {
	colr, cpal := table(data, "COLR"), table(data, "CPAL")
	if len(colr) < 14 || len(cpal) < 14 {
		return nil, errors.New("no COLR and CPAL tables")
	}
	u16 := func(b []byte, i int) int { return int(binary.BigEndian.Uint16(b[i:])) }
	u32 := func(b []byte, i int) int { return int(binary.BigEndian.Uint32(b[i:])) }
	glyph := func(b []byte, i int) sfnt.GlyphIndex { return sfnt.GlyphIndex(binary.BigEndian.Uint16(b[i:])) }
	nBase, baseOff, layerOff, nLayers := u16(colr, 2), u32(colr, 4), u32(colr, 8), u16(colr, 12)
	nColors, recOff, first := u16(cpal, 6), u32(cpal, 8), u16(cpal, 12)
	if baseOff+6*nBase > len(colr) || layerOff+4*nLayers > len(colr) || recOff+4*nColors > len(cpal) {
		return nil, errors.New("COLR or CPAL table truncated")
	}
	out := make(map[sfnt.GlyphIndex][]layer, nBase)
	for i := range nBase {
		rec := colr[baseOff+6*i:]
		start, n := u16(rec, 2), u16(rec, 4)
		if start+n > nLayers {
			return nil, errors.New("COLR layer out of range")
		}
		ls := make([]layer, n)
		for j := range ls {
			l := colr[layerOff+4*(start+j):]
			ls[j] = layer{glyph: glyph(l, 0), color: color.NRGBA{A: 0xff}}
			// 0xFFFF is the text color; black stands in for it.
			if p := u16(l, 2); p != 0xffff {
				if first+p >= nColors {
					return nil, errors.New("CPAL color out of range")
				}
				c := cpal[recOff+4*(first+p):]
				ls[j].color = color.NRGBA{R: c[2], G: c[1], B: c[0], A: c[3]}
			}
		}
		out[glyph(rec, 0)] = ls
	}
	return out, nil
}

// table returns the font table tag of an sfnt file, or nil.
func table(data []byte, tag string) []byte {
	if len(data) < 12 {
		return nil
	}
	for i := range int(binary.BigEndian.Uint16(data[4:])) {
		at := 12 + 16*i
		if at+16 > len(data) {
			return nil
		}
		rec := data[at : at+16]
		off, n := int(binary.BigEndian.Uint32(rec[8:])), int(binary.BigEndian.Uint32(rec[12:]))
		if string(rec[:4]) == tag && off+n <= len(data) {
			return data[off : off+n]
		}
	}
	return nil
}

// advance is the width of r in f, in ems.
func (f *face) advance(r rune) (float64, error) {
	var b sfnt.Buffer
	g, err := f.sfnt.GlyphIndex(&b, r)
	if err != nil {
		return 0, err
	}
	upem := fixed.I(int(f.sfnt.UnitsPerEm()))
	a, err := f.sfnt.GlyphAdvance(&b, g, upem, font.HintingNone)
	return float64(a) / float64(upem), err
}

// picture draws r's color glyph as a PNG with emojiPx pixels to the em,
// as wide as its advance and as high as the font's ascent and descent.
func (f *face) picture(r rune) ([]byte, error) {
	var b sfnt.Buffer
	g, err := f.sfnt.GlyphIndex(&b, r)
	if err != nil {
		return nil, err
	}
	adv, err := f.advance(r)
	if err != nil {
		return nil, err
	}
	pw, ph := int(adv*emojiPx+0.5), int((f.ascent+f.descent)*emojiPx+0.5)
	if pw <= 0 || ph <= 0 {
		return nil, fmt.Errorf("emoji %U has no size", r)
	}
	img := image.NewRGBA(image.Rect(0, 0, pw, ph))
	ls, ok := f.layers[g]
	if !ok {
		ls = []layer{{glyph: g, color: color.NRGBA{A: 0xff}}}
	}
	base := float32(f.ascent * emojiPx)
	for _, l := range ls {
		segs, err := f.sfnt.LoadGlyph(&b, l.glyph, fixed.I(emojiPx), nil)
		if err != nil {
			return nil, err
		}
		z := vector.NewRasterizer(pw, ph)
		// Glyph coordinates have their y axis down from the baseline.
		pt := func(p fixed.Point26_6) (float32, float32) {
			return float32(p.X) / 64, base + float32(p.Y)/64
		}
		for _, s := range segs {
			switch s.Op {
			case sfnt.SegmentOpMoveTo:
				z.ClosePath()
				z.MoveTo(pt(s.Args[0]))
			case sfnt.SegmentOpLineTo:
				z.LineTo(pt(s.Args[0]))
			case sfnt.SegmentOpQuadTo:
				x1, y1 := pt(s.Args[0])
				x2, y2 := pt(s.Args[1])
				z.QuadTo(x1, y1, x2, y2)
			case sfnt.SegmentOpCubeTo:
				x1, y1 := pt(s.Args[0])
				x2, y2 := pt(s.Args[1])
				x3, y3 := pt(s.Args[2])
				z.CubeTo(x1, y1, x2, y2, x3, y3)
			}
		}
		z.ClosePath()
		z.Draw(img, img.Bounds(), image.NewUniform(l.color), image.Point{})
	}
	var out bytes.Buffer
	err = png.Encode(&out, img)
	return out.Bytes(), err
}

// emoji makes the picture of r in the emoji font, once per document, and
// returns the key drawImage draws it by.
func (w *pdfWriter) emoji(r rune) (string, error) {
	key := fmt.Sprintf("emoji:%U", r)
	if _, ok := w.rasters[key]; ok {
		return key, nil
	}
	b, err := w.fonts["emoji"].picture(r)
	if err != nil {
		return "", err
	}
	if w.rasters == nil {
		w.rasters = map[string][]byte{}
	}
	w.rasters[key] = b
	return key, nil
}
