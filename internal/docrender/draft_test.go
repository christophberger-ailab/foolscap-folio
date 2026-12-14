package docrender

import (
	"context"
	imgpng "image/png"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/christophberger-ailab/foolscap-folio/internal/markdown"
)

func draftDoc(src string) *markdown.Document {
	d := markdown.Parse([]byte(src))
	d.Prepare(markdown.Options{Draft: true})
	return d
}

// A draft's commented passage is marked, and its thread follows it as a
// note; a todo is a marked TODO.
func TestDraftRuns(t *testing.T) {
	bb, err := FromMarkdown(draftDoc(`Say <!-- << {author="Ann" date="2026-11-01"} Check --><!-- <<+ {author="Bob"} Done -->this<!-- >> --> and ==TODO==.` + "\n"))
	if err != nil {
		t.Fatal(err)
	}
	runs := bb[0].Runs
	want := []Run{{Text: "Say "}, {Text: "this", Mark: true}, {Note: "Ann, 2026-11-01: Check\n» Bob: Done"}, {Text: " and "}, {Text: "TODO", Bold: true, Mark: true}, {Text: "."}}
	if len(runs) != len(want) {
		t.Fatalf("runs = %+v", runs)
	}
	for i := range want {
		if runs[i] != want[i] {
			t.Errorf("run %d = %+v, want %+v", i, runs[i], want[i])
		}
	}
}

// The notes stand in a column of their own right of the text, which is
// narrower for it.
func TestDraftNotesInTheMargin(t *testing.T) {
	pdftotext, err := exec.LookPath("pdftotext")
	if err != nil {
		t.Skip("pdftotext not installed")
	}
	path := filepath.Join(t.TempDir(), "out.pdf")
	body := strings.Repeat("word ", 200)
	if err := PDFMarkdown(context.Background(), path, draftDoc("Say <!-- << Margin note here -->this<!-- >> --> "+body+"\n"), Options{}); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command(pdftotext, "-layout", path, "-").Output()
	if err != nil {
		t.Fatal(err)
	}
	first := strings.SplitN(strings.TrimSpace(string(out)), "\n", 2)[0]
	if !strings.HasPrefix(first, "Say this word") || !strings.Contains(first, "Margin note") {
		t.Errorf("note not beside its line:\n%s", out)
	}
	plain := filepath.Join(t.TempDir(), "plain.pdf")
	if err := PDFMarkdown(context.Background(), plain, draftDoc("Say "+body+"\n"), Options{}); err != nil {
		t.Fatal(err)
	}
	ref, _ := exec.Command(pdftotext, "-layout", plain, "-").Output()
	if strings.Count(string(out), "\n") <= strings.Count(string(ref), "\n") {
		t.Errorf("text column not narrowed for the notes")
	}
}

// RENDER.DRAFT.7: a bookmarked page's 🔖 is set in the top right corner of
// the page its title is on, above the text, which it does not push down.
func TestDraftBookmarkInTheCorner(t *testing.T) {
	pdftotext, err := exec.LookPath("pdftotext")
	if err != nil {
		t.Skip("pdftotext not installed")
	}
	pdftocairo, err := exec.LookPath("pdftocairo")
	if err != nil {
		t.Skip("pdftocairo not installed")
	}
	render := func(src string) (path, words string) {
		path = filepath.Join(t.TempDir(), "out.pdf")
		if err := PDFMarkdown(context.Background(), path, draftDoc(src), Options{}); err != nil {
			t.Fatal(err)
		}
		out, err := exec.Command(pdftotext, "-bbox", path, "-").Output()
		if err != nil {
			t.Fatal(err)
		}
		return path, string(out)
	}
	filler := strings.Repeat("word ", 900)
	path, out := render("# Before\n\n" + filler + "\n\n# Marked\n\n::: {.folio-bookmark}\n🔖\n:::\n\nText\n")
	// The emoji is a picture, so the bookmark is what is drawn in the top
	// margin of the page at 1 pixel per point.
	for i, page := range strings.Split(out, "<page ")[1:] {
		png := filepath.Join(t.TempDir(), "page")
		n := strconv.Itoa(i + 1)
		if err := exec.Command(pdftocairo, "-png", "-r", "72", "-singlefile", "-f", n, "-l", n, path, png).Run(); err != nil {
			t.Fatal(err)
		}
		f, err := os.Open(png + ".png")
		if err != nil {
			t.Fatal(err)
		}
		img, err := imgpng.Decode(f)
		f.Close()
		if err != nil {
			t.Fatal(err)
		}
		xMin, xMax := -1, -1
		for y := 0; y < int(margin); y++ {
			for x := 0; x < img.Bounds().Dx(); x++ {
				if r, g, b, _ := img.At(x, y).RGBA(); r&g&b < 0xf000 {
					if xMin < 0 || x < xMin {
						xMin = x
					}
					xMax = max(xMax, x+1)
				}
			}
		}
		marked := strings.Contains(page, ">Marked<")
		if (xMax >= 0) != marked {
			t.Errorf("page %d: drawn in the top margin: %v, want %v", i+1, xMax >= 0, marked)
		}
		if marked && (float64(xMax) < pageW-margin-3 || float64(xMax) > pageW-margin+1 || float64(xMin) < pageW-margin-bookmarkSize-1) {
			t.Errorf("🔖 spans x %d to %d, want it to end at %.1f", xMin, xMax, pageW-margin)
		}
	}
	_, plain := render("# Before\n\n" + filler + "\n\n# Marked\n\nText\n")
	at := regexp.MustCompile(`yMin="([\d.]+)"[^>]*>Text<`)
	if a, b := at.FindStringSubmatch(out), at.FindStringSubmatch(plain); a == nil || b == nil || a[1] != b[1] {
		t.Errorf("the bookmark moved the text: %v, %v", a, b)
	}
}

// A todo shows its mark: TBD as TBD (issue #245).
func TestDraftTodoLabel(t *testing.T) {
	bb, err := FromMarkdown(draftDoc("Say TBD.\n"))
	if err != nil {
		t.Fatal(err)
	}
	if got, want := bb[0].Runs[1], (Run{Text: "TBD", Bold: true, Mark: true}); got != want {
		t.Errorf("run = %+v, want %+v", got, want)
	}
}
