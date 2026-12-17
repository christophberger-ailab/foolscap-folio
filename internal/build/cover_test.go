package build

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/christophberger-ailab/foolscap-folio/internal/config"
	"github.com/christophberger-ailab/foolscap-folio/internal/markdown"
)

const templateSVG = `<svg xmlns="http://www.w3.org/2000/svg" width="210" height="297">` +
	`<rect width="210" height="297" fill="#003366"/>` +
	`<path id="TITLE" fill="#ffffff" d="M21 50 h60 v15 h-60 z"/>%s</svg>`

// project writes the files to a new project and returns the selection of
// its one document.
func project(t *testing.T, files map[string]string) config.Selection {
	t.Helper()
	root := t.TempDir()
	for name, body := range files {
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
	sels, err := cfg.Expand(config.Request{})
	if err != nil {
		t.Fatal(err)
	}
	if len(sels) != 1 {
		t.Fatalf("%d selections", len(sels))
	}
	return sels[0]
}

const coverConfig = "formats:\n  handout: {type: [docx, pdf]}\n" +
	"audiences:\n  dev: {vars: {audience-template: _DEV, audience-label: developers}}\n"

func TestBookTitleAndSubtitle(t *testing.T) {
	sel := project(t, map[string]string{
		"folio.yml":      coverConfig,
		"book/index.qmd": "---\ntitle: Book\nsubtitle: For {audience-label}, {nobody}\n---\n\nIntro\n\n# Chapter\n",
	})
	var log []string
	doc, book, err := Document(sel, func(f string, a ...any) { log = append(log, fmt.Sprintf(f, a...)) })
	if err != nil {
		t.Fatal(err)
	}
	// The undefined variable is warned about, and left empty (issue #287).
	if book.Title != "Book" || book.Subtitle != "For developers, " || book.Anchor == "" {
		t.Errorf("book %+v", book)
	}
	if !strings.Contains(strings.Join(log, "\n"), "subtitle") {
		t.Errorf("no warning: %q", log)
	}
	html, _ := markdown.HTML(doc)
	if strings.Contains(html, ">Book<") || !strings.Contains(html, ">Chapter<") || !strings.Contains(html, "Intro") {
		t.Errorf("book title not taken out of the body:\n%s", html)
	}

	sel.Audience.Vars["nobody"] = "all"
	if _, book, _ = Document(sel, nil); book.Subtitle != "For developers, all" {
		t.Errorf("subtitle %q", book.Subtitle)
	}
}

func TestDefaultCover(t *testing.T) {
	sel := project(t, map[string]string{
		"folio.yml":      coverConfig,
		"book/index.qmd": "---\ntitle: Book\n---\n",
		BrandFile:        "meta:\n  fonts:\n    title: {font: Aptos Display, size: 40pt}\n    subtitle: {size: 24px}\n    h2: {font: Aptos, size: 16}\n",
	})
	b, err := loadBrand(sel.Config.Root, "")
	if err != nil {
		t.Fatal(err)
	}
	c, done, err := coverPage(sel, b, Book{Title: "Book", Subtitle: "Sub", Anchor: "book"}, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer done()
	if c.Image != "" || c.Anchor != "book" {
		t.Errorf("cover %+v", c)
	}
	ti, sub := c.Title, c.Subtitle
	if ti.Text != "Book" || ti.Font != "Aptos Display" || ti.Size != 40 || !ti.Center || ti.Y <= 0 {
		t.Errorf("title %+v", ti)
	}
	if sub.Text != "Sub" || sub.Size != 18 || !sub.Below {
		t.Errorf("subtitle %+v", sub)
	}
	headings, _, sizes := b.headings()
	if headings[1].Name != "Aptos" || headings[1].Size != 16 || sizes["h2"] != 16 {
		t.Errorf("headings %v, sizes %v", headings, sizes)
	}
}

// The most specific template the topic and audience have is filled in: its
// title placeholder takes the title, in its color; one without a subtitle
// placeholder shows no subtitle, with a warning.
func TestTemplateCover(t *testing.T) {
	both := strings.Replace(templateSVG, "%s", `<path id="subtitle" d="M21 80 h40 v8 h-40 z"/>`, 1)
	sel := project(t, map[string]string{
		"folio.yml":                           coverConfig,
		"book/index.qmd":                      "---\ntitle: Book\n---\n",
		BrandFile:                             "meta:\n  coverpage: /assets/templates/cover.svg\n",
		"assets/templates/cover.svg":          both,
		"assets/templates/cover_DEV.svg":      both,
		"assets/templates/cover_book_DEV.svg": strings.Replace(templateSVG, "%s", "", 1),
	})
	b, err := loadBrand(sel.Config.Root, "")
	if err != nil {
		t.Fatal(err)
	}
	var log []string
	c, done, err := coverPage(sel, b, Book{Title: "Book", Subtitle: "Sub"}, "", func(f string, a ...any) { log = append(log, fmt.Sprintf(f, a...)) })
	if err != nil {
		t.Fatal(err)
	}
	defer done()
	if _, err := os.Stat(c.Image); err != nil {
		t.Fatalf("no cover image: %v", err)
	}
	ti := c.Title
	if ti.Text != "Book" || ti.Center || ti.Color != [3]uint8{255, 255, 255} || ti.X < 0.09 || ti.X > 0.11 || ti.Y < 0.16 || ti.Y > 0.18 {
		t.Errorf("title %+v", ti)
	}
	if c.Subtitle.Text != "" || len(log) != 1 || !strings.Contains(log[0], "subtitle") {
		t.Errorf("subtitle %+v, log %q", c.Subtitle, log)
	}
	done()
	if _, err := os.Stat(c.Image); err == nil {
		t.Error("cover image left behind")
	}
}

// The sample template of issue #66: text placeholders. The texts take
// their place, font, size and color; the brand's meta.fonts win.
func TestSampleTemplateCover(t *testing.T) {
	sample, err := os.ReadFile("../../testdata/cover/sample.svg")
	if err != nil {
		t.Fatal(err)
	}
	sel := project(t, map[string]string{
		"folio.yml":                  coverConfig,
		"book/index.qmd":             "---\ntitle: Book\n---\n",
		BrandFile:                    "meta:\n  fonts:\n    subtitle: {font: Aptos, size: 12pt}\n  coverpage: /assets/templates/cover.svg\n",
		"assets/templates/cover.svg": string(sample),
	})
	b, err := loadBrand(sel.Config.Root, "")
	if err != nil {
		t.Fatal(err)
	}
	c, done, err := coverPage(sel, b, Book{Title: "Book", Subtitle: "Sub"}, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer done()
	gold := [3]uint8{0xfa, 0xbb, 0x55}
	ti, sub := c.Title, c.Subtitle
	if !ti.Baseline || ti.Center || ti.Size < 35.9 || ti.Size > 36.1 || ti.Font != "Source Sans 3" || ti.Color != gold {
		t.Errorf("title %+v", ti)
	}
	if x := 172.123 / 595.276; ti.X < x-0.001 || ti.X > x+0.001 || ti.X+ti.W > 1 {
		t.Errorf("title column %.3f + %.3f", ti.X, ti.W)
	}
	if y := (91.154 + 36) / 841.89; ti.Y < y-0.001 || ti.Y > y+0.001 {
		t.Errorf("title baseline %.4f, want %.4f", ti.Y, y)
	}
	if sub.Text != "Sub" || sub.Below || sub.Size != 12 || sub.Font != "Aptos" || sub.Color != gold {
		t.Errorf("subtitle %+v", sub)
	}
}

// A topic's own cover that is missing gives way to the brand's cover page
// template, if there is one (issue #75).
func TestMissingCoverFallsBackToTemplate(t *testing.T) {
	sel := project(t, map[string]string{
		"folio.yml":      "topics:\n  book: {cover: assets/cover.png}\nformats:\n  handout: {type: docx}\n",
		"book/index.qmd": "---\ntitle: Book\n---\n\nText.\n",
		BrandFile:        "meta:\n  coverpage: coverpage.svg\n",
		"coverpage.svg":  strings.Replace(templateSVG, "%s", "", 1),
	})
	var log []string
	if err := Render(sel, Options{}, func(f string, a ...any) { log = append(log, fmt.Sprintf(f, a...)) }); err != nil {
		t.Fatal(err)
	}
	all := strings.Join(log, "\n")
	if !strings.Contains(all, "assets/cover.png not found") || !strings.Contains(all, "coverpage.svg") || strings.Contains(all, "placeholder") {
		t.Errorf("log:\n%s", all)
	}
}

// The meta fields of _brand.yml take folio.yml's variables (issue #80).
func TestBrandMetaVariables(t *testing.T) {
	sel := project(t, map[string]string{
		"folio.yml":      coverConfig,
		"book/index.qmd": "---\ntitle: Book\n---\n",
		BrandFile: "meta:\n  coverpage: 'assets/templates/coverpage{audience-template}.svg'\n" +
			"  fonts:\n    title: {font: 'Sans{audience-template}', size: 20pt}\n",
		"assets/templates/coverpage_DEV.svg": strings.Replace(templateSVG, "%s", "", 1),
	})
	b, err := loadBrand(sel.Config.Root, "")
	if err != nil {
		t.Fatal(err)
	}
	if err = b.interpolate(sel.Vars()); err != nil {
		t.Fatal(err)
	}
	if b.Meta.Coverpage != "assets/templates/coverpage_DEV.svg" || b.Meta.Fonts["title"].Font != "Sans_DEV" {
		t.Errorf("meta %+v", b.Meta)
	}
	tpl, err := coverTemplate(sel, b.dir, b.Meta.Coverpage)
	if err != nil || filepath.Base(tpl) != "coverpage_DEV.svg" {
		t.Errorf("template %q, %v", tpl, err)
	}

	b.Meta.Coverpage = "cover{nobody}.svg"
	if err = b.interpolate(sel.Vars()); err == nil || !strings.Contains(err.Error(), "meta: coverpage") || !strings.Contains(err.Error(), "nobody") {
		t.Errorf("undefined variable: %v", err)
	}
	var none *brand
	if err = none.interpolate(sel.Vars()); err != nil {
		t.Errorf("no brand: %v", err)
	}
}

// A render resolves the variables before it looks for the template.
func TestRenderBrandMetaVariables(t *testing.T) {
	sel := project(t, map[string]string{
		"folio.yml":                          coverConfig,
		"book/index.qmd":                     "---\ntitle: Book\n---\n\nText.\n",
		BrandFile:                            "meta:\n  coverpage: 'assets/templates/coverpage{audience-template}.svg'\n",
		"assets/templates/coverpage_DEV.svg": strings.Replace(templateSVG, "%s", "", 1),
	})
	var log []string
	if err := Render(sel, Options{}, func(f string, a ...any) { log = append(log, fmt.Sprintf(f, a...)) }); err != nil {
		t.Fatal(err)
	}
	if all := strings.Join(log, "\n"); strings.Contains(all, "not found") {
		t.Errorf("log:\n%s", all)
	}
}

// resolveXML resolves {{name}} placeholders in XML text, escaped, and
// warns once about each that has no variable, which is left empty (issue #287); {name} is left alone, as
// style sheets have braces of their own (issue #124).
func TestResolveXML(t *testing.T) {
	var log []string
	resolve := resolveXML(map[string]string{"version": "dev", "owner": "A & B"}, "cover", func(f string, a ...any) { log = append(log, fmt.Sprintf(f, a...)) })
	got := string(resolve([]byte(`<t>{{version}} {{ owner }} {{nope}} {version}{{nope}}</t>`)))
	if want := `<t>dev A &amp; B  {version}</t>`; got != want {
		t.Errorf("got %s, want %s", got, want)
	}
	if len(log) != 1 || !strings.Contains(log[0], "nope") || !strings.Contains(log[0], "cover") {
		t.Errorf("log %q", log)
	}
}

// The texts of a cover page template resolve their {{name}} placeholders
// against the selection's variables and _variables.yml.
func TestTemplateCoverVariables(t *testing.T) {
	sel := project(t, map[string]string{
		"folio.yml":      coverConfig,
		"_variables.yml": "version: dev\n",
		"book/index.qmd": "---\ntitle: Book\n---\n",
		BrandFile:        "meta:\n  coverpage: cover.svg\n",
		"cover.svg":      strings.Replace(templateSVG, "%s", `<text x="20" y="200">{{version}} {{nobody}}</text>`, 1),
	})
	b, err := loadBrand(sel.Config.Root, "")
	if err != nil {
		t.Fatal(err)
	}
	var log []string
	_, done, err := coverPage(sel, b, Book{Title: "Book"}, "", func(f string, a ...any) { log = append(log, fmt.Sprintf(f, a...)) })
	if err != nil {
		t.Fatal(err)
	}
	defer done()
	all := strings.Join(log, "\n")
	if !strings.Contains(all, "nobody") || strings.Contains(all, "version") {
		t.Errorf("log %q", log)
	}
}
