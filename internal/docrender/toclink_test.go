package docrender

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/christophberger-ailab/foolscap-folio/internal/markdown"
)

// pageAnnots counts the link annotations of each page of the PDF, in page order.
func pageAnnots(t *testing.T, b []byte) []int {
	t.Helper()
	re := regexp.MustCompile(`/Type /Page\n  /Parent 2 0 R\n  /Resources [^\n]*\n(?:  /Annots \[([^\]]*)\]\n)?`)
	var n []int
	for _, m := range re.FindAllSubmatch(b, -1) {
		n = append(n, len(bytes.Fields(m[1]))/3)
	}
	return n
}

// Each entry of the contents links to its heading, from the contents
// page (issue #281).
func TestContentsEntriesAreLinks(t *testing.T) {
	src := "# One {#one}\n\n" + strings.Repeat("Text and more text. ", 600) + "\n\n# Two\n\n## Two detail\n\nEnd.\n"
	d := markdown.Parse([]byte(src))
	d.Prepare(markdown.Options{})
	out := filepath.Join(t.TempDir(), "b.pdf")
	if err := PDFMarkdown(context.Background(), out, d, Options{TOC: true}); err != nil {
		t.Fatal(err)
	}
	checkContentsLinks(t, out, 3)
}

// Headings without an ID are linked as well.
func TestContentsLinksHeadingsWithoutID(t *testing.T) {
	var bb []Block
	for _, s := range []string{"One", "Two"} {
		bb = append(bb, Block{Level: 1, Runs: []Run{{Text: s}}}, Block{Runs: []Run{{Text: "Text."}}})
	}
	out := filepath.Join(t.TempDir(), "b.pdf")
	if err := layoutPDF(context.Background(), out, bb, Options{TOC: true}); err != nil {
		t.Fatal(err)
	}
	checkContentsLinks(t, out, 2)
}

// checkContentsLinks checks that the first page of the PDF at path holds
// all its want links, and that each resolves to a destination.
func checkContentsLinks(t *testing.T, path string, want int) {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	annots := pageAnnots(t, b)
	if len(annots) == 0 || annots[0] != want || slices.ContainsFunc(annots[1:], func(n int) bool { return n > 0 }) {
		t.Errorf("links by page = %v, want %d on the contents page only", annots, want)
	}
	links := regexp.MustCompile(`/Subtype /Link /Rect \[[^\]]*\] /Border \[0 0 0\] /Dest \[`)
	if n := len(links.FindAll(b, -1)); n != want {
		t.Errorf("%d links resolve, want %d", n, want)
	}
}
