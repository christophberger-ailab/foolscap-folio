package build

import (
	"archive/zip"
	"bytes"
	"fmt"
	"image"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/christophberger-ailab/foolscap-folio/internal/config"
	"github.com/christophberger-ailab/foolscap-folio/internal/markdown"
)

// bundleProject writes a project of two topics bundled as "guide", plus
// files, and returns the selections of the bundle.
func bundleProject(t *testing.T, formats string, files map[string]string) []config.Selection {
	t.Helper()
	root := t.TempDir()
	all := map[string]string{
		"folio.yml": "formats:\n" + formats + "\nbundles:\n  guide:\n    title: Superguide\n" +
			"    subtitle: All you need to know\n    topics: [user, admin]\n",
		"user/index.md":  "---\ntitle: User Guide\n---\n\nFor users.\n",
		"user/start.md":  "---\norder: 1\n---\n# Start\n\n## Install\n",
		"admin/index.md": "---\ntitle: Admin Guide\n---\n",
		"admin/setup.md": "# Setup\n\n## Users\n",
	}
	for k, v := range files {
		all[k] = v
	}
	for name, body := range all {
		p := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	cfg, err := config.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	sels, err := cfg.Expand(config.Request{Topics: []string{"guide"}})
	if err != nil {
		t.Fatal(err)
	}
	return sels
}

// A bundle's document has the bundle's title on its cover and each topic
// as a volume, numbered as a book of its own (issue #273).
func TestBundleDocument(t *testing.T) {
	sel := bundleProject(t, "  handout: {type: pdf, numbered_headings: true}", nil)[0]
	doc, book, err := Document(sel, nil)
	if err != nil {
		t.Fatal(err)
	}
	if book.Title != "Superguide" || book.Subtitle != "All you need to know" {
		t.Errorf("book %+v", book)
	}
	html, err := markdown.HTML(doc)
	if err != nil {
		t.Fatal(err)
	}
	order := []string{"folio-toc", "folio-volume", ">User Guide<", "For users.", ">1 Start<", ">1.1 Install<",
		"folio-volume", ">Admin Guide<", ">1 Setup<", ">1.1 Users<"}
	rest := html
	for _, want := range order {
		i := strings.Index(rest, want)
		if i < 0 {
			t.Fatalf("missing %q, or out of order, in:\n%s", want, html)
		}
		rest = rest[i+len(want):]
	}
	if n := strings.Count(html, "folio-toc"); n != 1 {
		t.Errorf("%d contents markers, want 1", n)
	}
}

// A bundle's document is written under the bundle's name, its cover from
// _brand.yml's meta: bundle-coverpage where there is one.
func TestRenderBundle(t *testing.T) {
	cover := strings.Replace(templateSVG, "%s", "", 1)
	for _, tc := range []struct {
		brand, missing string
	}{
		{"meta:\n  coverpage: assets/templates/nope.svg\n  bundle-coverpage: assets/templates/bundle.svg\n", ""},
		{"meta:\n  coverpage: assets/templates/bundle.svg\n", ""},
		{"meta:\n  coverpage: assets/templates/bundle.svg\n  bundle-coverpage: assets/templates/none.svg\n", "none.svg"},
	} {
		sel := bundleProject(t, "  handout: {type: [docx, pdf]}", map[string]string{
			BrandFile:                     tc.brand,
			"assets/templates/bundle.svg": cover,
		})[0]
		var log []string
		if err := Render(sel, Options{}, func(f string, a ...any) { log = append(log, fmt.Sprintf(f, a...)) }); err != nil {
			t.Fatal(err)
		}
		all := strings.Join(log, "\n")
		// The volumes' covers come from meta: coverpage.
		guide := strings.Join(slices.DeleteFunc(log, func(l string) bool { return !strings.Contains(l, "topic guide:") }), "\n")
		if notFound := strings.Contains(guide, "not found"); notFound != (tc.missing != "") || !strings.Contains(guide, tc.missing) {
			t.Errorf("%s: log:\n%s", tc.brand, all)
		}
		for _, ext := range []string{"docx", "pdf"} {
			if _, err := os.Stat(filepath.Join(sel.Config.Root, "_output", "handout", "guide."+ext)); err != nil {
				t.Error(err)
			}
		}
	}
}

// A bundle's website is a site of its topics alone, titled as the bundle.
func TestRenderBundleSite(t *testing.T) {
	sel := bundleProject(t, "  web: {type: html}", nil)[0]
	if err := Render(sel, Options{}, nil); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(sel.Config.Root, "_output", "web-guide")
	index, err := os.ReadFile(filepath.Join(dir, "index.html"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(index), "Superguide") {
		t.Errorf("site not titled as the bundle:\n%s", index)
	}
	for _, topic := range []string{"user", "admin"} {
		if _, err := os.Stat(filepath.Join(dir, topic)); err != nil {
			t.Error(err)
		}
	}
}

// A bundle's document has the bundle's cover in front and each volume's
// own cover before the volume: the topic's cover image, or the topic's
// cover page template of meta: coverpage with the topic's title and
// subtitle (issue #279).
func TestRenderBundleVolumeCovers(t *testing.T) {
	var img bytes.Buffer
	if err := png.Encode(&img, image.NewGray(image.Rect(0, 0, 21, 29))); err != nil {
		t.Fatal(err)
	}
	color := func(c string) string {
		return strings.Replace(strings.Replace(templateSVG, "#003366", c, 1), "%s", `<path id="subtitle" fill="#ffffff" d="M21 80 h60 v10 h-60 z"/>`, 1)
	}
	sel := bundleProject(t, "  handout: {type: [docx, pdf]}", map[string]string{
		"folio.yml": "formats:\n  handout: {type: [docx, pdf]}\ntopics:\n  user: {}\n  admin: {cover: assets/admin.png}\n" +
			"bundles:\n  guide:\n    title: Superguide\n    topics: [user, admin]\n",
		"user/index.md":                   "---\ntitle: User Guide\nsubtitle: For everyday use\n---\n\nFor users.\n",
		"assets/admin.png":                img.String(),
		BrandFile:                         "meta:\n  coverpage: assets/templates/cover.svg\n  bundle-coverpage: assets/templates/bundle.svg\n",
		"assets/templates/bundle.svg":     color("#003366"),
		"assets/templates/cover_user.svg": color("#663300"),
	})[0]
	var log []string
	if err := Render(sel, Options{}, func(f string, a ...any) { log = append(log, fmt.Sprintf(f, a...)) }); err != nil {
		t.Fatal(err)
	}
	if all := strings.Join(log, "\n"); strings.Contains(all, "warning") {
		t.Errorf("log:\n%s", all)
	}
	out := filepath.Join(sel.Config.Root, "_output", "handout", "guide")
	z, err := zip.OpenReader(out + ".docx")
	if err != nil {
		t.Fatal(err)
	}
	defer z.Close()
	var doc string
	media := map[string]bool{}
	for _, f := range z.File {
		r, _ := f.Open()
		b, _ := io.ReadAll(r)
		r.Close()
		switch {
		case f.Name == "word/document.xml":
			doc = string(b)
		case strings.HasPrefix(f.Name, "word/media/"):
			media[string(b)] = true
		}
	}
	rest := doc
	for _, want := range []string{">Superguide<", ">User Guide<", ">For everyday use<", "folio cover", ">User Guide<", ">For users.<", "folio cover", ">Admin Guide<"} {
		i := strings.Index(rest, want)
		if i < 0 {
			t.Fatalf("missing %q, or out of order, in:\n%s", want, doc)
		}
		rest = rest[i+len(want):]
	}
	if !media[img.String()] || len(media) != 3 {
		t.Errorf("%d distinct cover images, want the bundle's, the user guide's and admin.png", len(media))
	}
	pdf, err := os.ReadFile(out + ".pdf")
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(string(pdf), "/Subtype /Image"); n < 3 {
		t.Errorf("%d images in the PDF, want the three covers", n)
	}
}
