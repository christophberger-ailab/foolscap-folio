package site

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"
)

// A project written in plain .md files builds like one in .qmd files.
func TestBuildMarkdownPages(t *testing.T) {
	root, out := t.TempDir(), filepath.Join(t.TempDir(), "out")
	write(t, root, "index.md", "---\ntitle: Home\n---\n\nWelcome home.\n")
	write(t, root, "guide/index.md", "---\ntitle: Guide\n---\n\n# Guide\n\nIntro.\n")
	write(t, root, "guide/page.md", "---\ntitle: A Page\n---\n\n# A Page\n\n[back](index.md)\n")
	o := Options{Root: root, OutDir: out, Title: "T", Topics: []Topic{{Name: "g", Folder: "guide"}}}
	if err := Build(o); err != nil {
		t.Fatal(err)
	}
	has(t, "home", read(t, out, "index.html"), "Welcome home.")
	has(t, "page", read(t, out, "guide/page.html"), "A Page", `href="index.html"`)
}

// A topic folder without any page is an error, not a crash.
func TestBuildEmptyTopic(t *testing.T) {
	root, out := t.TempDir(), filepath.Join(t.TempDir(), "out")
	write(t, root, "guide/notes.txt", "not a page")
	o := Options{Root: root, OutDir: out, Title: "T", Topics: []Topic{{Name: "g", Folder: "guide"}}}
	if err := Build(o); err == nil {
		t.Fatal("want an error for a topic without pages")
	}
}

// A relative link that climbs out of the project root and back in through
// the root's own name -- written where the tree sits inside a larger one --
// resolves to the page it names, as it does on disk.
func TestBuildLinkThroughRootName(t *testing.T) {
	root := filepath.Join(t.TempDir(), "sources_md")
	out := filepath.Join(t.TempDir(), "out")
	write(t, root, "guide/page.md", "# Page\n\n[file](../../sources_md/some/path/file.md#sec) [dir](../../sources_md/some/)\n")
	write(t, root, "some/index.md", "# Some\n")
	write(t, root, "some/path/file.md", "# File\n\n## Sec\n")
	var logs []string
	o := Options{Root: root, OutDir: out, Title: "T",
		Topics: []Topic{{Name: "g", Folder: "guide"}, {Name: "s", Folder: "some"}},
		Log:    func(f string, a ...any) { logs = append(logs, fmt.Sprintf(f, a...)) }}
	if err := Build(o); err != nil {
		t.Fatal(err)
	}
	has(t, "page", read(t, out, "guide/page.html"), `href="../some/path/file.html#sec"`, `href="../some/index.html"`)
	for _, l := range logs {
		if strings.HasPrefix(l, "warning") {
			t.Errorf("unexpected %s", l)
		}
	}
}

// A link to a page that exists but is not part of the site -- a folder that
// is no topic, or a topic not selected -- says so instead of "not found".
func TestBuildLinkOutsideSite(t *testing.T) {
	root, out := t.TempDir(), filepath.Join(t.TempDir(), "out")
	write(t, root, "guide/page.md", "# Page\n\n[other](../other/file.md)\n")
	write(t, root, "other/file.md", "# File\n")
	var logs []string
	o := Options{Root: root, OutDir: out, Title: "T", Topics: []Topic{{Name: "g", Folder: "guide"}},
		Log: func(f string, a ...any) { logs = append(logs, fmt.Sprintf(f, a...)) }}
	if err := Build(o); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(logs, "\n"); !strings.Contains(got, `"../other/file.md" is not a page of the site`) {
		t.Errorf("want a not-in-site warning, got:\n%s", got)
	}
}

// Every page of the site has its Markdown beside its HTML, as the page
// shows it: front matter, HTML comments, todo marks and the content the
// selection drops taken out, shortcodes expanded; the HTML does not link
// to it (issue #229).
func TestBuildPageSource(t *testing.T) {
	root, out := t.TempDir(), filepath.Join(t.TempDir(), "out")
	write(t, root, "index.md", "---\ntitle: Home\n---\n\nWelcome.\n")
	write(t, root, "guide/index.qmd", "---\ntitle: Guide\n---\n\n# Guide\n\nIntro {{x}}.\n")
	write(t, root, "guide/page.qmd", "---\ntitle: A Page\nsecret: yes\n---\n\n# A Page\n\nText <!-- hidden --> ==TODO== more.\n\n::: {.pol}\nPolice only.\n:::\n\nEnd.\n")
	o := Options{Root: root, OutDir: out, Title: "T", Topics: []Topic{{Name: "g", Folder: "guide"}},
		Keep:   func(classes []string) bool { return !contains(classes, "pol") },
		Expand: func(s string) (string, error) { return strings.ReplaceAll(s, "{{x}}", "expanded"), nil }}
	if err := Build(o); err != nil {
		t.Fatal(err)
	}
	md := read(t, out, "guide/page.md")
	has(t, "page.md", md, "# A Page", "Text   more.", "End.\n")
	hasNot(t, "page.md", md, "secret", "hidden", "TODO", "Police", "---")
	has(t, "guide/index.md", read(t, out, "guide/index.md"), "Intro expanded.")
	has(t, "guide.md", read(t, out, "guide.md"), "Intro expanded.")
	has(t, "index.md", read(t, out, "index.md"), "Welcome.")
	hasNot(t, "page.html", read(t, out, "guide/page.html"), "page.md")
}

// A page beside a folder of its name with an index page of its own is an
// error: name.qmd and name/index.qmd are the same page (issue #242). So a
// folder's Markdown under the folder's name never meets a page of that
// name (issue #229).
func TestBuildPageSourceNameClash(t *testing.T) {
	root, out := t.TempDir(), filepath.Join(t.TempDir(), "out")
	write(t, root, "docs/index.qmd", "# Docs\n")
	write(t, root, "docs/a.qmd", "---\norder: 1\n---\n# Page A\n")
	write(t, root, "docs/a/index.qmd", "---\norder: 2\n---\n# Folder A\n")
	o := Options{Root: root, OutDir: out, Title: "T", Topics: []Topic{{Name: "d", Folder: "docs"}}}
	if err := Build(o); err == nil || !strings.Contains(err.Error(), "docs/a.qmd and docs/a/index.qmd are the same page") {
		t.Errorf("err = %v, want the clash", err)
	}
}

// An image's max-width reaches the page's HTML as a style, in a figure,
// in a paragraph and in a callout (issues #219, #228).
func TestBuildImageMaxWidth(t *testing.T) {
	root, out := t.TempDir(), filepath.Join(t.TempDir(), "out")
	write(t, root, "guide/index.qmd", "# Guide\n\n![image](/url/img.jpg){max-width=20em}\n\nText ![x](/x.jpg){max-width=20em} more.\n\n::: {.callout-note}\n![c](/c.jpg){max-width=20em}\n:::\n")
	o := Options{Root: root, OutDir: out, Title: "T", Topics: []Topic{{Name: "g", Folder: "guide"}}}
	if err := Build(o); err != nil {
		t.Fatal(err)
	}
	page := read(t, out, "guide/index.html")
	if n := strings.Count(page, `style="max-width:20em"`); n != 3 {
		t.Errorf("%d images with max-width, want 3:\n%s", n, page)
	}
}
