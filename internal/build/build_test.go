package build

import (
	"archive/zip"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/christophberger-ailab/foolscap-folio/internal/config"
	"github.com/christophberger-ailab/foolscap-folio/internal/docx"
	"github.com/christophberger-ailab/foolscap-folio/internal/markdown"
)

// A document titles a callout without a title of its own from the user's
// translations (Config.CalloutTitles) for the project's language.
func TestDocumentTranslatesCalloutTitles(t *testing.T) {
	root := t.TempDir()
	write := func(name, body string) {
		p := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("folio.yml", "lang: fr\nformats:\n  handout: {type: docx}\n")
	write("book/index.qmd", "---\ntitle: Book\n---\n\n::: {.callout-warning}\nBody\n:::\n")
	cfg, err := config.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	cfg.CalloutTitles = map[string]map[string]string{"fr": {"warning": "Attention"}}
	sels, err := cfg.Expand(config.Request{Formats: []string{"handout"}})
	if err != nil {
		t.Fatal(err)
	}
	doc, _, err := Document(sels[0], nil)
	if err != nil {
		t.Fatal(err)
	}
	html, err := markdown.HTML(doc)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(html, `<div class="callout-title">Attention</div>`) {
		t.Errorf("callout not titled in French:\n%s", html)
	}
}

// A format's section_prefix and chapter_prefix number the document's
// sections and chapters in the project's language (issue #96).
func TestFlattenPrefixesSectionsAndChapters(t *testing.T) {
	root := t.TempDir()
	for name, body := range map[string]string{
		"folio.yml":                "lang: de\nformats:\n  handout: {type: docx, section_prefix: true, chapter_prefix: true}\n",
		"book/index.md":            "# Book\n",
		"book/part/index.md":       "---\norder: 1\n---\n# Grundlagen\n",
		"book/part/chapter.md":     "---\norder: 1\n---\n# Einstieg\n",
		"book/part/chapter/sub.md": "# Detail\n",
	} {
		p := filepath.Join(root, name)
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
	text, _, err := Flatten(sels[0], nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"# Teil 1: Grundlagen", "# Kapitel 1: Einstieg", "\n## Detail"} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q:\n%s", want, text)
		}
	}
}

// A render styles the website, the DOCX and the PDF by the brand file: the
// project's, or else the user's (Config.UserBrand).
func TestRenderAppliesTheBrand(t *testing.T) {
	user := brandProject(t, brandStyleYML)
	for name, own := range map[string]bool{"project": true, "user": false} {
		root := t.TempDir()
		if own {
			root = brandProject(t, brandStyleYML)
		}
		for file, body := range map[string]string{
			"folio.yml":      "formats:\n  web: {type: html}\n  handout: {type: [docx, pdf]}\n",
			"book/index.qmd": "---\ntitle: Book\n---\n\n# Book\n\nText.\n",
		} {
			os.MkdirAll(filepath.Join(root, filepath.Dir(file)), 0o755)
			os.WriteFile(filepath.Join(root, file), []byte(body), 0o644)
		}
		cfg, err := config.Load(root)
		if err != nil {
			t.Fatal(err)
		}
		cfg.UserBrand = filepath.Join(user, BrandFile)
		sels, err := cfg.Expand(config.Request{})
		if err != nil {
			t.Fatal(err)
		}
		var log []string
		if err := Run(Options{Selections: sels}, func(f string, a ...any) { log = append(log, f) }); err != nil {
			t.Fatalf("%s: %v\n%s", name, err, strings.Join(log, "\n"))
		}
		out := filepath.Join(root, "_output")
		css, err := os.ReadFile(filepath.Join(out, "web", "_site", "brand.css"))
		if err != nil || !strings.Contains(string(css), "--accent:#003366") {
			t.Errorf("%s: brand.css: %v\n%s", name, err, css)
		}
		if _, err := os.Stat(filepath.Join(out, "web", "_site", "fonts", "1-Sans-Regular.ttf")); err != nil {
			t.Errorf("%s: font not copied: %v", name, err)
		}
		page, _ := os.ReadFile(filepath.Join(out, "web", "index.html"))
		if !strings.Contains(string(page), "_site/brand.css") {
			t.Errorf("%s: page does not link the brand", name)
		}
		for _, f := range []string{"handout/book.docx", "handout/book.pdf"} {
			if _, err := os.Stat(filepath.Join(out, f)); err != nil {
				t.Errorf("%s: %v", name, err)
			}
		}
	}
}

// The contents of a DOCX get their page numbers from LibreOffice only when
// the render asks for it.
func TestUpdateTOCIsOptIn(t *testing.T) {
	root := t.TempDir()
	for file, body := range map[string]string{
		"folio.yml":      "formats:\n  handout: {type: docx, toc: true}\n",
		"book/index.qmd": "---\ntitle: Book\n---\n\n# Book\n\nText.\n",
	} {
		os.MkdirAll(filepath.Join(root, filepath.Dir(file)), 0o755)
		os.WriteFile(filepath.Join(root, file), []byte(body), 0o644)
	}
	cfg, err := config.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	sels, err := cfg.Expand(config.Request{})
	if err != nil {
		t.Fatal(err)
	}
	calls := 0
	defer func(f func(string) (bool, error)) { paginate = f }(paginate)
	paginate = func(string) (bool, error) { calls++; return true, nil }

	if err := Run(Options{Selections: sels}, nil); err != nil || calls != 0 {
		t.Errorf("without the option: %v, %d calls", err, calls)
	}
	if err := Run(Options{Selections: sels, UpdateTOC: true}, nil); err != nil || calls != 1 {
		t.Errorf("with the option: %v, %d calls", err, calls)
	}
	// A dry run touches nothing.
	if err := Run(Options{Selections: sels, UpdateTOC: true, DryRun: true}, nil); err != nil || calls != 1 {
		t.Errorf("dry run: %v, %d calls", err, calls)
	}
	// A contents list that cannot be updated fails the render, with the file written.
	paginate = func(string) (bool, error) { return false, docx.ErrNoOffice }
	var log []string
	err = Run(Options{Selections: sels, UpdateTOC: true}, func(f string, a ...any) { log = append(log, fmt.Sprintf(f, a...)) })
	if err == nil || !strings.Contains(strings.Join(log, "\n"), "LibreOffice") {
		t.Errorf("no LibreOffice: %v\n%s", err, strings.Join(log, "\n"))
	}
	if _, err := os.Stat(filepath.Join(root, "_output", "handout", "book.docx")); err != nil {
		t.Error(err)
	}
}

// A render leaves out the folders and files that carry another audience's
// audience-template suffix, and everything below them (#92).
func TestRenderSkipsOtherAudiencesPaths(t *testing.T) {
	root := t.TempDir()
	for name, body := range map[string]string{
		"folio.yml":                  "formats:\n  web: {type: html}\n  handout: {type: docx}\naudiences:\n  std:\n  abc: {vars: {audience-template: _ABC}}\n",
		"book/index.md":              "# Book\n",
		"book/plain.md":              "# Plain page\n",
		"book/chapter1_ABC/index.md": "# ABC chapter\n",
		"book/chapter1_ABC/sub.md":   "# ABC sub page\n",
		"book/extra_ABC.md":          "# ABC page\n",
	} {
		p := filepath.Join(root, name)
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
	for aud, want := range map[string]bool{"std": false, "abc": true} {
		sels, err := cfg.Expand(config.Request{Formats: []string{"handout"}, Audiences: []string{aud}})
		if err != nil {
			t.Fatal(err)
		}
		text, _, err := Flatten(sels[0], nil)
		if err != nil {
			t.Fatal(err)
		}
		for _, s := range []string{"ABC chapter", "ABC sub page", "ABC page"} {
			if got := strings.Contains(text, s); got != want {
				t.Errorf("%s document: has %q = %v, want %v", aud, s, got, want)
			}
		}
		if !strings.Contains(text, "Plain page") {
			t.Errorf("%s document lost the plain page", aud)
		}

		sels, err = cfg.Expand(config.Request{Formats: []string{"web"}, Audiences: []string{aud}})
		if err != nil {
			t.Fatal(err)
		}
		out := t.TempDir()
		if err := Site(sels[0], out, nil); err != nil {
			t.Fatal(err)
		}
		for _, p := range []string{"book/chapter1_ABC/index.html", "book/chapter1_ABC/sub.html", "book/extra_ABC.html"} {
			_, err := os.Stat(filepath.Join(out, p))
			if got := err == nil; got != want {
				t.Errorf("%s site: has %s = %v, want %v", aud, p, got, want)
			}
		}
	}
}

// A website's pages end in the project's footer, its placeholders
// resolved from the page's front matter, else _variables.yml, else
// folio.yml (issue #115), and the date, with the page's topic; a
// placeholder without a variable is shown as written, with a
// warning.
func TestSiteFooter(t *testing.T) {
	root := t.TempDir()
	for file, body := range map[string]string{
		"folio.yml":       "lang: de\nvars: {owner: Acme, version: 0.9}\nfooter: \"{owner} · {topic} · {{version}} · {{ date }} · {nope}\"\nformats:\n  web: {type: html}\ntopics:\n  book: {vars: {owner: Book Co}}\n",
		"book/third.qmd":  "---\ntitle: Third\norder: 2\nversion: 2.0-beta\nowner: Page Co\n---\n\n# Third\n",
		"_variables.yml":  "version: 1.2\ndate: 2026-03-05\ndate_format: D. MON YYYY\n",
		"book/index.qmd":  "---\ntitle: Book\n---\n\n# Book\n\nText.\n",
		"book/second.qmd": "---\ntitle: Second\norder: 1\n---\n\n# Second\n\nIt is {{< var date >}}.\n",
	} {
		os.MkdirAll(filepath.Join(root, filepath.Dir(file)), 0o755)
		os.WriteFile(filepath.Join(root, file), []byte(body), 0o644)
	}
	cfg, err := config.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	sels, err := cfg.Expand(config.Request{})
	if err != nil {
		t.Fatal(err)
	}
	var log []string
	if err := Run(Options{Selections: sels}, func(f string, a ...any) { log = append(log, fmt.Sprintf(f, a...)) }); err != nil {
		t.Fatal(err)
	}
	read := func(name string) string {
		b, _ := os.ReadFile(filepath.Join(root, "_output", "web", name))
		return string(b)
	}
	if want := `<footer class="page-footer">Book Co · book · 1.2 · 5. März 2026 · {nope}</footer>`; !strings.Contains(read("book/second.html"), want) {
		t.Errorf("topic page lacks %s", want)
	}
	if want := `<footer class="page-footer">Page Co · book · 2.0-beta · 5. März 2026 · {nope}</footer>`; !strings.Contains(read("book/third.html"), want) {
		t.Errorf("page with front matter lacks %s", want)
	}
	if want := `<footer class="page-footer">Acme ·  · 1.2 · 5. März 2026 · {nope}</footer>`; !strings.Contains(read("index.html"), want) {
		t.Errorf("home page lacks %s", want)
	}
	if !strings.Contains(read("book/second.html"), "It is 5. März 2026.") {
		t.Error("page: the var shortcode does not give the date")
	}
	warned := 0
	for _, l := range log {
		if strings.Contains(l, "footer") && strings.Contains(l, "nope") {
			warned++
		}
	}
	if warned != 2 {
		t.Errorf("want a warning per topic and the home page, got %d:\n%s", warned, strings.Join(log, "\n"))
	}
}

// writeProject writes files into a new project and returns its root.
func writeProject(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	for name, body := range files {
		p := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

// docxPart returns a part of a written DOCX.
func docxPart(t *testing.T, path, name string) string {
	t.Helper()
	zr, err := zip.OpenReader(path)
	if err != nil {
		t.Fatal(err)
	}
	defer zr.Close()
	for _, f := range zr.File {
		if f.Name == name {
			r, err := f.Open()
			if err != nil {
				t.Fatal(err)
			}
			defer r.Close()
			b, err := io.ReadAll(r)
			if err != nil {
				t.Fatal(err)
			}
			return string(b)
		}
	}
	return ""
}

// A document has the page footer of folio.yml, its variables resolved
// from _variables.yml, as the website has (issue #124).
func TestDocumentHasTheFooter(t *testing.T) {
	root := writeProject(t, map[string]string{
		"folio.yml":      "footer: \"Version {{version}} of {topic}\"\nformats:\n  handout: {type: [docx, pdf]}\n",
		"_variables.yml": "version: dev\n",
		"book/index.md":  "# Book\n\nText.\n",
	})
	cfg, err := config.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	sels, err := cfg.Expand(config.Request{})
	if err != nil {
		t.Fatal(err)
	}
	if err := Run(Options{Selections: sels}, nil); err != nil {
		t.Fatal(err)
	}
	footer := docxPart(t, filepath.Join(root, "_output", "handout", "book.docx"), "word/folio-footer.xml")
	if !strings.Contains(footer, ">Version dev of book</w:t>") {
		t.Errorf("footer = %s", footer)
	}
}

// A format with numbered_headings numbers a document's chapters and the
// headings below them (issue #124).
func TestDocumentNumbersHeadings(t *testing.T) {
	root := writeProject(t, map[string]string{
		"folio.yml":             "formats:\n  handout: {type: docx, numbered_headings: true, chapter_prefix: true}\n  plain: {type: pdf}\n",
		"book/index.md":         "# Book\n",
		"book/part/index.md":    "---\norder: 1\n---\n# Basics\n",
		"book/part/chapter.md":  "---\norder: 1\n---\n# Start\n\n## Install\n\n## Notes {.unnumbered}\n",
		"book/part/chapter2.md": "---\norder: 2\n---\n# Next\n\n## Run\n",
	})
	cfg, err := config.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, format := range []string{"handout", "plain"} {
		sels, err := cfg.Expand(config.Request{Formats: []string{format}})
		if err != nil {
			t.Fatal(err)
		}
		doc, _, err := Document(sels[0], nil)
		if err != nil {
			t.Fatal(err)
		}
		html, _ := markdown.HTML(doc)
		want := []string{">Kapitel 1: Start<", ">1.1 Install<", ">Notes<", ">Kapitel 2: Next<", ">2.1 Run<"}
		if format == "plain" {
			want = []string{">Start<", ">Install<", ">Next<", ">Run<"}
		}
		for _, w := range want {
			w = strings.ReplaceAll(w, "Kapitel", "Chapter")
			if !strings.Contains(html, w) {
				t.Errorf("%s: missing %q:\n%s", format, w, html)
			}
		}
	}
}

// Issue #179: a website format with section_prefix and chapter_prefix
// puts them before its sections' and chapters' titles, in the project's
// language, as a document does.
func TestSitePrefixesSectionsAndChapters(t *testing.T) {
	root := writeProject(t, map[string]string{
		"folio.yml":            "lang: de\nformats:\n  web: {type: html, section_prefix: true, chapter_prefix: true}\n",
		"book/index.md":        "# Book\n",
		"book/part/index.md":   "---\norder: 1\n---\n# Basics\n",
		"book/part/chapter.md": "---\norder: 1\n---\n# Start\n",
	})
	cfg, err := config.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	sels, err := cfg.Expand(config.Request{})
	if err != nil {
		t.Fatal(err)
	}
	out := t.TempDir()
	if err := Site(sels[0], out, nil); err != nil {
		t.Fatal(err)
	}
	for page, want := range map[string]string{"book/part/index.html": ">Teil 1: Basics</h1>", "book/part/chapter.html": ">Kapitel 1: Start</h1>"} {
		b, err := os.ReadFile(filepath.Join(out, page))
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(b), want) {
			t.Errorf("%s: missing %q:\n%s", page, want, b)
		}
	}
}

// Issue #181: a render leaves out the paths folio.yml's ignore patterns
// name, the document and the website alike; without them it leaves out
// nothing, "_" pages included.
func TestRenderIgnores(t *testing.T) {
	for yml, want := range map[string][]bool{
		"formats:\n  web: {type: html}\n  doc: {type: pdf}\n":                        {true, true},
		"ignore: [\"**/OLD/\"]\nformats:\n  web: {type: html}\n  doc: {type: pdf}\n": {true, false},
	} {
		root := writeProject(t, map[string]string{
			"folio.yml":            yml,
			"book/index.md":        "# Book\n",
			"book/_under.md":       "# Under\n",
			"book/part/OLD/old.md": "# Old\n",
		})
		cfg, err := config.Load(root)
		if err != nil {
			t.Fatal(err)
		}
		sels, err := cfg.Expand(config.Request{})
		if err != nil {
			t.Fatal(err)
		}
		for _, sel := range sels {
			var has func(name, text string) bool
			if sel.Format.IsWeb() {
				out := t.TempDir()
				if err := Site(sel, out, nil); err != nil {
					t.Fatal(err)
				}
				has = func(name, _ string) bool {
					_, err := os.Stat(filepath.Join(out, "book", filepath.FromSlash(name)+".html"))
					return err == nil
				}
			} else {
				text, _, err := Flatten(sel, nil)
				if err != nil {
					t.Fatal(err)
				}
				has = func(_, title string) bool { return strings.Contains(text, "# "+title) }
			}
			for i, page := range [][2]string{{"_under", "Under"}, {"part/OLD/old", "Old"}} {
				if got := has(page[0], page[1]); got != want[i] {
					t.Errorf("%s, %s: has %s = %v, want %v", yml, sel.Format.Name, page[0], got, want[i])
				}
			}
		}
	}
}

// With chapters_per_part, a document numbers its chapters within each
// section, after the section's number (issue #207).
func TestDocumentNumbersChaptersPerPart(t *testing.T) {
	root := writeProject(t, map[string]string{
		"folio.yml":            "formats:\n  handout: {type: docx, numbered_headings: true, chapter_prefix: true, chapters_per_part: true}\n",
		"book/index.md":        "# Book\n",
		"book/one/index.md":    "---\norder: 1\n---\n# Basics\n",
		"book/one/chapter.md":  "---\norder: 1\n---\n# Start\n\n## Install\n",
		"book/one/chapter2.md": "---\norder: 2\n---\n# Next\n",
		"book/two/index.md":    "---\norder: 2\n---\n# Advanced\n",
		"book/two/chapter.md":  "---\norder: 1\n---\n# Tuning\n\n## Cache\n",
	})
	cfg, err := config.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	sels, err := cfg.Expand(config.Request{})
	if err != nil {
		t.Fatal(err)
	}
	doc, _, err := Document(sels[0], nil)
	if err != nil {
		t.Fatal(err)
	}
	html, _ := markdown.HTML(doc)
	for _, w := range []string{">Chapter 1.1: Start<", ">1.1.1 Install<", ">Chapter 1.2: Next<", ">Chapter 2.1: Tuning<", ">2.1.1 Cache<"} {
		if !strings.Contains(html, w) {
			t.Errorf("missing %q:\n%s", w, html)
		}
	}
}

// A document resolves its cross-references: across its pages, to a page's
// heading by the page's id, to numbered figures, and to the headings of
// another topic as plain text, with warnings (issue: cross-references).
func TestDocumentResolvesReferences(t *testing.T) {
	root := writeProject(t, map[string]string{
		"folio.yml": "formats:\n  handout: {type: docx, numbered_headings: true, numbered_figures: true}\n" +
			"topics:\n  book: {}\n  other: {}\n",
		"book/index.md":         "# Book\n",
		"book/part/index.md":    "---\norder: 1\n---\n# Basics\n",
		"book/part/chapter.md":  "---\norder: 1\n---\n# Start\n\n## Overview\n\n![The Picture](pic.png)\n\nSee [](#next:overview), [](#fig-the-picture) and [](#run){.number}.\n",
		"book/part/chapter2.md": "---\norder: 2\nid: next\n---\n# Next\n\n## Overview\n\n## Run\n\nBack to [](#start), [there](/book/part/chapter.md#overview), [](#elsewhere) and [](#nowhere).\n",
		"other/index.md":        "# Other\n\n## Elsewhere\n",
	})
	cfg, err := config.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	sels, err := cfg.Expand(config.Request{Topics: []string{"book"}})
	if err != nil {
		t.Fatal(err)
	}
	var log []string
	doc, _, err := Document(sels[0], func(f string, a ...any) { log = append(log, fmt.Sprintf(f, a...)) })
	if err != nil {
		t.Fatal(err)
	}
	html, _ := markdown.HTML(doc)
	for _, w := range []string{
		`<figcaption>Figure 1: The Picture</figcaption>`,
		`See <a href="#overview-2">2.1, Overview</a>, <a href="#fig-the-picture">Figure 1, The Picture</a> and <a href="#run">2.2</a>.`,
		`Back to <a href="#bm-book-part-chapter">1, Start</a>, <a href="#overview">there</a>, Elsewhere and ??nowhere.`,
	} {
		if !strings.Contains(html, w) {
			t.Errorf("missing %q:\n%s", w, html)
		}
	}
	warnings := strings.Join(log, "\n")
	for _, w := range []string{`"#elsewhere"`, `"#nowhere"`} {
		if !strings.Contains(warnings, w) {
			t.Errorf("no warning about %s:\n%s", w, warnings)
		}
	}
}

// A figure that a reference points to is a bookmark in the DOCX, and the
// PDF renders with the link to it.
func TestDocumentLinksFigures(t *testing.T) {
	root := writeProject(t, map[string]string{
		"folio.yml":     "formats:\n  handout: {type: [docx, pdf], numbered_figures: true}\n",
		"book/index.md": "# Book\n\n## Pictures\n\n![The Picture](pic.png)\n\nSee [](#fig-the-picture).\n",
	})
	cfg, err := config.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	sels, err := cfg.Expand(config.Request{})
	if err != nil {
		t.Fatal(err)
	}
	if err := Run(Options{Selections: sels}, nil); err != nil {
		t.Fatal(err)
	}
	body := docxPart(t, filepath.Join(root, "_output", "handout", "book.docx"), "word/document.xml")
	for _, w := range []string{`w:name="fig-the-picture"`, `<w:hyperlink w:anchor="fig-the-picture"`, ">Figure 1, The Picture<", ">Figure 1: The Picture<"} {
		if !strings.Contains(body, w) {
			t.Errorf("missing %s in the DOCX", w)
		}
	}
	if _, err := os.Stat(filepath.Join(root, "_output", "handout", "book.pdf")); err != nil {
		t.Error(err)
	}
}

// Checking the references reports those to nothing, the ambiguous ones
// and those that name a page by its path.
func TestCheckReferences(t *testing.T) {
	root := writeProject(t, map[string]string{
		"folio.yml":      "topics:\n  book: {}\n  other: {}\n",
		"book/index.md":  "# Book\n\n## Overview\n\n[](#overview) [](#elsewhere) [](#nowhere) [](#other/index:overview) [](#common)\n",
		"book/a.md":      "# A\n\n## Common\n",
		"other/index.md": "# Other\n\n## Overview\n\n## Elsewhere\n\n## Common\n",
	})
	cfg, err := config.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, p := range CheckReferences(cfg) {
		got = append(got, p.File+": "+p.Message)
	}
	all := strings.Join(got, "\n")
	if len(got) != 3 {
		t.Errorf("got %d problems:\n%s", len(got), all)
	}
	for _, w := range []string{`book/index.md: reference "#nowhere"`, `book/index.md: reference "#other/index:overview" names its page by its path`, `"#common" on page "book": 2 headings`} {
		if !strings.Contains(all, w) {
			t.Errorf("missing %q in\n%s", w, all)
		}
	}
}

// ProjectTargets numbers the headings and figures as a format that
// numbers them does: each topic as its book (issue #161).
func TestProjectTargetsNumbers(t *testing.T) {
	root := writeProject(t, map[string]string{
		"folio.yml":            "formats:\n  handout: {type: docx, numbered_headings: true, numbered_figures: true}\n",
		"book/index.md":        "# Book\n",
		"book/part/index.md":   "---\norder: 1\n---\n# Basics\n",
		"book/part/chapter.md": "---\norder: 1\n---\n# Start\n\n## Install\n\n![Pic](p.png)\n",
	})
	cfg, err := config.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, x := range ProjectTargets(cfg, cfg.Formats[0].Value) {
		got[x.Page+":"+x.Key] = x.Number
	}
	for k, w := range map[string]string{"book/part/chapter:start": "1", "book/part/chapter:install": "1.1", "book/part/chapter:fig-pic": "Figure 1"} {
		if got[k] != w {
			t.Errorf("%s: number %q, want %q (all: %v)", k, got[k], w, got)
		}
	}
	for _, x := range ProjectTargets(cfg, config.Format{}) {
		if x.Number != "" {
			t.Errorf("unnumbered: %s:%s has %q", x.Page, x.Key, x.Number)
		}
	}
}

// UI.3-4-10, issue #189: ProjectTargets numbers the headings as the document does,
// so content the document leaves out — a slide with its own chapter-level
// title, speaker notes, a callout's title heading, content for another
// format — counts for nothing.
func TestProjectTargetsNumberAsTheDocument(t *testing.T) {
	page := "# %s\n\n::: slide\n# Slide\n:::\n\n::: notes\n## Notes\n:::\n\n" +
		"::: {.callout-tip}\n## Tip\nText\n:::\n\n::: {.content-visible when-format=\"html\"}\n## Web only\n:::\n\n## %s\n"
	root := writeProject(t, map[string]string{
		"folio.yml":     "formats:\n  handout: {type: docx, numbered_headings: true, chapter_prefix: true}\n",
		"book/index.md": "# Book\n",
		"book/one.md":   "---\norder: 1\n---\n" + fmt.Sprintf(page, "One", "First"),
		"book/two.md":   "---\norder: 2\n---\n" + fmt.Sprintf(page, "Two", "Second"),
		"book/three.md": "---\norder: 3\n---\n" + fmt.Sprintf(page, "Three", "Third"),
	})
	cfg, err := config.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, x := range ProjectTargets(cfg, cfg.Formats[0].Value) {
		got[x.Key] = x.Number
	}
	for k, w := range map[string]string{"first": "1.1", "second": "2.1", "third": "3.1"} {
		if got[k] != w {
			t.Errorf("%s: number %q, want %q (all: %v)", k, got[k], w, got)
		}
	}
}

// Issue #194: a slide's heading is no target a reference reaches.
func TestCheckReferencesSkipsSlides(t *testing.T) {
	root := writeProject(t, map[string]string{
		"folio.yml":     "topics:\n  book: {}\n",
		"book/index.md": "# Book\n\n::: slide\n## On a slide\n:::\n\n[](#on-a-slide)\n",
	})
	cfg, err := config.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	if got := CheckReferences(cfg); len(got) != 1 || !strings.Contains(got[0].Message, `"#on-a-slide"`) {
		t.Errorf("got %+v, want the reference to the slide reported", got)
	}
}

// Issue #194: ProjectTargets has no slide's or speaker notes' headings,
// numbered or not.
func TestProjectTargetsSkipsSlides(t *testing.T) {
	root := writeProject(t, map[string]string{
		"folio.yml":     "formats:\n  handout: {type: docx, numbered_headings: true}\n",
		"book/index.md": "# Book\n\n::: slide\n## On a slide\n:::\n\n::: notes\n## Note\n:::\n",
	})
	cfg, err := config.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range []config.Format{cfg.Formats[0].Value, {}} {
		for _, x := range ProjectTargets(cfg, f) {
			if x.Key == "on-a-slide" || x.Key == "note" {
				t.Errorf("format %+v: target %s:%s", f, x.Page, x.Key)
			}
		}
	}
}

// Issue #246: the headings below a part's title are its chapters, numbered
// before the chapter pages below the part.
func TestProjectTargetsNumberChaptersInParts(t *testing.T) {
	for _, tc := range []struct {
		format string
		want   map[string]string
	}{
		{"{type: docx, numbered_headings: true, chapters_per_part: true}",
			map[string]string{"inline": "1.1", "detail": "1.1.1", "page": "1.2", "sub": "1.2.1"}},
		{"{type: docx, numbered_headings: true, chapter_prefix: true, chapters_per_part: true}",
			map[string]string{"inline": "Chapter 1.1", "detail": "1.1.1", "page": "Chapter 1.2", "sub": "1.2.1"}},
	} {
		root := writeProject(t, map[string]string{
			"folio.yml":                    "formats:\n  handout: " + tc.format + "\n",
			"book/index.md":                "# Book\n",
			"book/part1/index.md":          "---\norder: 1\n---\n# Part 1\n\n## Inline\n\n### Detail\n",
			"book/part1/chapter1/index.md": "---\norder: 1\n---\n# Page\n\n## Sub\n",
		})
		cfg, err := config.Load(root)
		if err != nil {
			t.Fatal(err)
		}
		got := map[string]string{}
		for _, x := range ProjectTargets(cfg, cfg.Formats[0].Value) {
			got[x.Key] = x.Number
		}
		for k, w := range tc.want {
			if got[k] != w {
				t.Errorf("%s: %s: number %q, want %q (all: %v)", tc.format, k, got[k], w, got)
			}
		}
	}
}

// Issue #252: a figure whose identifier a heading of its page has already
// is no problem for a render as long as nothing refers to it, so the
// render does not warn; the linter does (see CheckReferences).
func TestDocumentLeavesClashesToTheLinter(t *testing.T) {
	root := writeProject(t, map[string]string{
		"folio.yml":     "topics:\n  book: {}\n",
		"book/index.md": "# Book\n\n## Setup\n\n![Setup](a.png){#setup}\n",
	})
	cfg, err := config.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	sels, err := cfg.Expand(config.Request{Topics: []string{"book"}})
	if err != nil {
		t.Fatal(err)
	}
	var log []string
	if _, _, err := Document(sels[0], func(f string, a ...any) { log = append(log, fmt.Sprintf(f, a...)) }); err != nil {
		t.Fatal(err)
	}
	if s := strings.Join(log, "\n"); strings.Contains(s, "cannot be referenced") {
		t.Errorf("the render warns about the clash:\n%s", s)
	}
	got := CheckReferences(cfg)
	if len(got) != 1 || got[0].File != "book/index.md" || !strings.Contains(got[0].Message, `figure "Setup"`) {
		t.Errorf("CheckReferences = %+v, want the clash reported", got)
	}
}

// Issue #255: a website format with `subpages: true` ends each page that
// has subpages in their table.
func TestSiteSubpages(t *testing.T) {
	root := t.TempDir()
	for file, body := range map[string]string{
		"folio.yml":       "formats:\n  web: {type: html, subpages: true}\ntopics:\n  book: {}\n",
		"book/index.qmd":  "---\ntitle: Book\n---\n\n# Book\n",
		"book/second.qmd": "---\ntitle: Second\n---\n\n# Second\n",
	} {
		os.MkdirAll(filepath.Join(root, filepath.Dir(file)), 0o755)
		os.WriteFile(filepath.Join(root, file), []byte(body), 0o644)
	}
	cfg, err := config.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	sels, err := cfg.Expand(config.Request{})
	if err != nil {
		t.Fatal(err)
	}
	if err := Run(Options{Selections: sels}, func(string, ...any) {}); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(filepath.Join(root, "_output", "web", "book", "index.html"))
	if want := `<a href="second.html">Second</a></td>`; !strings.Contains(string(b), want) {
		t.Errorf("book/index.html lacks %s", want)
	}
}
