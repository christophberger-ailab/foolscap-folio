package docrender

import (
	"bytes"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Issue #259: emoji are drawn in color, not as monochrome outlines.
func TestEmojiInColor(t *testing.T) {
	w := testWriter(t)
	key, err := w.emoji('🔴')
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(bytes.NewReader(w.rasters[key]))
	if err != nil {
		t.Fatal(err)
	}
	b := img.Bounds()
	r, g, bl, a := img.At(b.Dx()/2, b.Dy()/2).RGBA()
	if a < 0xf000 || r < 0xc000 || g > 0x8000 || bl > 0x8000 {
		t.Errorf("center of 🔴 is %x %x %x %x, want opaque red", r, g, bl, a)
	}
	if _, _, _, a := img.At(0, 0).RGBA(); a != 0 {
		t.Error("corner of 🔴 is not transparent")
	}
}

func TestEmojiInPDFAreImages(t *testing.T) {
	doc := &Document{Blocks: []Node{
		{T: "Para", C: []byte(`[{"t":"Str","c":"Status"},{"t":"Space"},{"t":"Str","c":"🔴🟢🔴"}]`)},
	}}
	out := filepath.Join(t.TempDir(), "out.pdf")
	if err := PDF(out, doc, Options{}); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	// Each emoji is one picture with a transparency mask, embedded once.
	if n := strings.Count(string(b), "/SMask"); n != 2 {
		t.Errorf("%d emoji pictures, want 2", n)
	}
	if strings.Contains(string(b), "/BaseFont /emoji") {
		t.Error("the emoji font is embedded as text font")
	}
}
