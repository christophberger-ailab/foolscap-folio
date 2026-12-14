package site

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

func write(t *testing.T, root, rel, content string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, root, rel string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatalf("missing %s: %v", rel, err)
	}
	return string(b)
}

func has(t *testing.T, name, s string, subs ...string) {
	t.Helper()
	for _, sub := range subs {
		if !strings.Contains(s, sub) {
			t.Errorf("%s: missing %q", name, sub)
		}
	}
}

func hasNot(t *testing.T, name, s string, subs ...string) {
	t.Helper()
	for _, sub := range subs {
		if strings.Contains(s, sub) {
			t.Errorf("%s: unexpected %q", name, sub)
		}
	}
}

func project(t *testing.T) (root, out string) {
	root, out = t.TempDir(), filepath.Join(t.TempDir(), "out")
	write(t, root, "dispatcher/index.qmd", "---\ntitle: Dispatcher\norder: 1\n---\n\n# Dispatcher\n\nIntro.\n")
	write(t, root, "dispatcher/a/index.qmd", "---\ntitle: Page A\norder: 1\n---\n\n# Page A\n\nText.\n\n## First\n\n### Deep\n\n#### Too deep\n\n## Second\n\n::: pol\nPOLICE ONLY\n:::\n")
	write(t, root, "dispatcher/b.qmd", "---\ntitle: Page B\norder: 2\n---\n\n# Page B\n\n"+
		"[abs dir](/dispatcher/a/) [abs](/dispatcher/a) [abs idx](/dispatcher/a/index.qmd) [abs html](/dispatcher/a/index.html)\n"+
		"[rel](a/index.qmd#second) [dot](./a/) [other topic](/x/page.qmd) [up](../x/page.qmd)\n"+
		"[ext](https://example.org/a.qmd) [mail](mailto:a@b.c) [frag](#here) [missing](nope.qmd)\n\n"+
		"![Pic](/assets/pic.png)\n\n![Rel](../assets/pic.png)\n\n[doc](/assets/doc.pdf)\n")
	write(t, root, "dispatcher/group/sub/index.qmd", "---\ntitle: Sub\n---\n\n# Sub\n\n## Heading Two\n\n### Heading Three\n")
	write(t, root, "x/index.qmd", "---\ntitle: Xtopic\n---\n\n# Xtopic\n")
	write(t, root, "x/page.qmd", "---\ntitle: X Page\n---\n\nNo headings here.\n")
	write(t, root, "assets/pic.png", "PNG")
	write(t, root, "assets/doc.pdf", "PDF")
	return
}

func opts(root, out string) Options {
	return Options{
		Root: root, OutDir: out, Title: "Test Site", Lang: "de",
		Topics: []Topic{{Name: "d", Folder: "dispatcher"}, {Name: "x", Folder: "x", Title: "Custom X"}},
		Keep:   func(classes []string) bool { return !contains(classes, "pol") },
	}
}

func contains(l []string, s string) bool {
	for _, x := range l {
		if x == s {
			return true
		}
	}
	return false
}

func TestBuild(t *testing.T) {
	root, out := project(t)
	var logs []string
	o := opts(root, out)
	o.Log = func(f string, a ...any) {
		logs = append(logs, strings.TrimSpace(strings.ReplaceAll(f, "%", "")+" "+anyStr(a)))
	}
	if err := Build(o); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"index.html", "dispatcher/index.html", "dispatcher/a/index.html", "dispatcher/b.html",
		"dispatcher/group/sub/index.html", "x/index.html", "x/page.html", "assets/pic.png", "assets/doc.pdf",
		"_site/style.css", "_site/site.js"} {
		if _, err := os.Stat(filepath.Join(out, filepath.FromSlash(f))); err != nil {
			t.Errorf("missing output %s", f)
		}
	}
	if _, err := os.Stat(filepath.Join(out, "dispatcher/group/index.html")); err == nil {
		t.Error("directory without index page got a page")
	}
	if read(t, out, "assets/pic.png") != "PNG" {
		t.Error("image not copied")
	}

	// links
	b := read(t, out, "dispatcher/b.html")
	has(t, "b", b,
		`<title>Page B – Test Site</title>`,
		`<html lang="de">`,
		`href="a/index.html"`,
		`href="a/index.html#second"`,
		`href="../x/page.html"`,
		`href="https://example.org/a.qmd"`, `href="mailto:a@b.c"`, `href="#here"`, `href="nope.qmd"`,
		`src="../assets/pic.png"`, `href="../assets/doc.pdf"`,
		`href="../_site/style.css"`)
	art := regexp.MustCompile(`(?s)<article.*?</article>`).FindString(b)
	if n := strings.Count(art, `href="a/index.html"`); n != 5 {
		t.Errorf("want 5 links to a/index.html in the article, got %d", n)
	}
	hasNot(t, "article", art, `.qmd#`, `/dispatcher/`, `"/x/page`)
	if !strings.Contains(strings.Join(logs, "\n"), "nope.qmd") {
		t.Errorf("no warning for missing link: %v", logs)
	}

	// conditional content, headings
	a := read(t, out, "dispatcher/a/index.html")
	hasNot(t, "a", a, "POLICE ONLY")
	has(t, "a", a, `<h2 `, `id="first"`)

	// navbar
	nav := regexp.MustCompile(`(?s)<nav id="topics".*?</nav>`).FindString(b)
	has(t, "nav", nav, `href="index.html" class="active" aria-current="true">Dispatcher`, `href="../x/index.html">Custom X`)
	has(t, "brand", b, `class="site-title" href="../index.html">Test Site`)

	// sidebar
	side := regexp.MustCompile(`(?s)<aside id="sidebar".*?</aside>`).FindString(b)
	has(t, "sidebar", side, `<a href="b.html" aria-current="page">Page B</a>`, `<a href="a/index.html">Page A</a>`,
		`<span class="group">Group</span>`, `href="group/sub/index.html"`)
	if strings.Count(side, "aria-current") != 1 {
		t.Errorf("exactly one current page expected: %s", side)
	}
	hasNot(t, "sidebar", side, "Custom X")
	// branch containing the current page is open
	sub := read(t, out, "dispatcher/group/sub/index.html")
	has(t, "sub", sub, `<details open><summary><span class="group">Group</span>`)
	side = regexp.MustCompile(`(?s)<aside id="sidebar".*?</aside>`).FindString(b)
	hasNot(t, "closed", side, `<details open><summary><span class="group">`)

	// TOC: headings 1 and 2 below the title
	toc := regexp.MustCompile(`(?s)<aside class="toc".*?</aside>`).FindString(a)
	has(t, "toc", toc, `Auf dieser Seite`, `href="#first"`, `href="#deep"`, `href="#second"`)
	hasNot(t, "toc", toc, "too-deep")
	if strings.Contains(b, `class="toc"`) {
		t.Error("page without headings should have no TOC")
	}
	xp := read(t, out, "x/page.html")
	hasNot(t, "xp", xp, `<aside class="toc"`)

	// a website keeps a page's headings as written, however deep the
	// page sits (issue #96)
	has(t, "sub", sub, `<h1 `, `<h2 `, `<h3 `)
	hasNot(t, "sub", sub, `<h4 `)
	subToc := regexp.MustCompile(`(?s)<aside class="toc".*?</aside>`).FindString(sub)
	has(t, "subtoc", subToc, `href="#heading-two"`, `href="#heading-three"`)
	has(t, "a", a, `<h1 `)

	// prev/next
	has(t, "pager", b, `rel="prev" href="a/index.html"`)
	hasNot(t, "pager", b, `rel="next" href="a`)
	has(t, "pager", a, `rel="prev" href="../index.html"`, `rel="next" href="../b.html"`)

	// landing page lists topics
	home := read(t, out, "index.html")
	has(t, "home", home, `href="dispatcher/index.html"`, `href="x/index.html"`, `Custom X`, `href="_site/style.css"`)
}

func anyStr(a []any) string {
	var s []string
	for _, x := range a {
		if v, ok := x.(string); ok {
			s = append(s, v)
		}
	}
	return strings.Join(s, " ")
}

func TestExtraStylesheets(t *testing.T) {
	root, out := project(t)
	write(t, root, "styles/audiences.scss", ".pol { background: lightblue; }\n")
	o := opts(root, out)
	o.CSS = []string{filepath.Join(root, "styles", "audiences.scss")}
	if err := Build(o); err != nil {
		t.Fatal(err)
	}
	has(t, "copy", read(t, out, "_site/css/1-audiences.css"), ".pol { background: lightblue; }")
	has(t, "home", read(t, out, "index.html"), `href="_site/css/1-audiences.css"`)
	sub := read(t, out, "dispatcher/a/index.html")
	has(t, "sub", sub, `href="../../_site/css/1-audiences.css"`)
	if strings.Index(sub, "_site/style.css") > strings.Index(sub, "_site/css/1-audiences.css") {
		t.Error("extra stylesheet linked before the site's own")
	}
}

func TestHomePageAndExpand(t *testing.T) {
	root, out := project(t)
	write(t, root, "index.qmd", "---\ntitle: Start\n---\n\n# Welcome\n\n[Go](/dispatcher/b.qmd) {{< hello >}}\n")
	o := opts(root, out)
	o.Expand = func(s string) (string, error) { return strings.ReplaceAll(s, "{{< hello >}}", "HELLO"), nil }
	if err := Build(o); err != nil {
		t.Fatal(err)
	}
	home := read(t, out, "index.html")
	has(t, "home", home, `href="dispatcher/b.html"`, "HELLO", `<title>Start – Test Site</title>`)
	hasNot(t, "home", home, `<aside id="sidebar"`)
}

func TestNoEscapeFromRoot(t *testing.T) {
	root, out := project(t)
	secret := filepath.Join(filepath.Dir(root), "secret.txt")
	_ = os.WriteFile(secret, []byte("s"), 0o644)
	write(t, root, "x/page.qmd", "---\ntitle: P\n---\n\n![a](../../secret.txt) [b](/../secret.txt)\n")
	if err := Build(opts(root, out)); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(out, "secret.txt")); err == nil {
		t.Error("file outside root copied")
	}
	hasNot(t, "x", read(t, out, "x/page.html"), `src="../secret.txt"`)
}

func TestExampleProject(t *testing.T) {
	root := filepath.Join("..", "..", "testdata", "project")
	root, _ = filepath.Abs(root)
	out := filepath.Join(t.TempDir(), "o")
	err := Build(Options{Root: root, OutDir: out, Lang: "de", Topics: []Topic{{Name: "book", Folder: "book"}},
		Keep: func([]string) bool { return true }})
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"book/index.html", "book/erster/alpha/tief/index.html", "book/dritter_FW/seite.html", "assets/images/bord.png"} {
		if _, err := os.Stat(filepath.Join(out, f)); err != nil {
			t.Errorf("missing %s", f)
		}
	}
	has(t, "alpha", read(t, out, "book/erster/alpha/index.html"), `src="../../../assets/images/bord.png"`)
	has(t, "book", read(t, out, "book/index.html"), `href="erster/alpha/index.html"`)
}

func TestSearch(t *testing.T) {
	root, out := project(t)
	write(t, root, "x/page.qmd", "---\ntitle: X Page\n---\n\nSome *emphasised* text &amp; `code` <b>raw</b>\n\n<script>alert(1)</script>\n\nNext para.\n")
	if err := Build(opts(root, out)); err != nil {
		t.Fatal(err)
	}
	// Fuse.js's web worker search: the class for the page and the script its workers run
	has(t, "fuse", read(t, out, "_site/fuse-worker.mjs"), "Fuse.js v7.5", "class FuseWorker")
	has(t, "worker", read(t, out, "_site/fuse.worker.mjs"), "Fuse.js v7.5", "self.onmessage")
	if _, err := os.Stat(filepath.Join(out, "_site/fuse.min.js")); err == nil {
		t.Error("the search on the page, fuse.min.js, is still written")
	}
	idx := read(t, out, "_site/search.js")
	if !strings.HasPrefix(idx, "window.folioSearch=") {
		t.Fatalf("index does not define window.folioSearch: %.60s", idx)
	}
	var docs []struct{ T, U, S, B string }
	if err := json.Unmarshal([]byte(strings.TrimSuffix(strings.TrimPrefix(idx, "window.folioSearch="), ";\n")), &docs); err != nil {
		t.Fatal(err)
	}
	by := map[string]struct{ T, U, S, B string }{}
	for _, d := range docs {
		by[d.U] = d
	}
	if _, ok := by["index.html"]; ok {
		t.Error("generated landing page indexed")
	}
	x, ok := by["x/page.html"]
	if !ok {
		t.Fatalf("x/page.html not indexed: %v", docs)
	}
	if x.T != "X Page" || x.S != "Custom X" {
		t.Errorf("title/section: %+v", x)
	}
	if x.B != "X Page Some emphasised text & code raw Next para." {
		t.Errorf("body text: %q", x.B)
	}
	if a := by["dispatcher/a/index.html"]; strings.Contains(a.B, "POLICE") || !strings.Contains(a.B, "First") {
		t.Errorf("filtered body: %q", a.B)
	}
	hasNot(t, "index", idx, "<script")

	// every page has the field, with the base to resolve the index's URLs
	sub := read(t, out, "dispatcher/a/index.html")
	has(t, "sub", sub, `class="search" data-base="../../"`, `type="search"`, `aria-label="Suche"`,
		`<button type="button" class="search-clear" aria-label="Suche löschen" hidden>`,
		`<span class="search-busy" role="status" aria-label="Suche läuft" hidden></span>`)
	has(t, "home", read(t, out, "index.html"), `class="search" data-base=""`)
}

// The site titles a callout without a title of its own from the user's
// translations for the site's language.
func TestCalloutTitlesAreTranslated(t *testing.T) {
	root, out := project(t)
	write(t, root, "x/page.qmd", "---\ntitle: X Page\n---\n\n::: {.callout-note}\nBody\n:::\n")
	o := opts(root, out)
	o.Lang = "fr"
	o.CalloutTitles = map[string]map[string]string{"fr": {"note": "Remarque"}}
	if err := Build(o); err != nil {
		t.Fatal(err)
	}
	has(t, "x/page", read(t, out, "x/page.html"), `<div class="callout-title">Remarque</div>`)
}

// The brand's stylesheet comes after the site's own and before the
// format's, and its font files are copied beside it.
func TestBrandStylesheet(t *testing.T) {
	root, out := project(t)
	write(t, root, "fonts/Sans.ttf", "FONT")
	write(t, root, "custom.css", "body{}")
	o := opts(root, out)
	o.BrandCSS = ":root{--accent:#003366}\n"
	o.BrandFonts = map[string]string{"1-Sans.ttf": filepath.Join(root, "fonts", "Sans.ttf")}
	o.CSS = []string{filepath.Join(root, "custom.css")}
	if err := Build(o); err != nil {
		t.Fatal(err)
	}
	page := read(t, out, "dispatcher/b.html")
	style, brand, custom := strings.Index(page, `href="../_site/style.css"`), strings.Index(page, `href="../_site/brand.css"`), strings.Index(page, "_site/css/1-custom.css")
	if style < 0 || brand < style || custom < brand {
		t.Errorf("stylesheets at %d, %d, %d", style, brand, custom)
	}
	if got := read(t, out, "_site/brand.css"); got != o.BrandCSS {
		t.Errorf("brand.css = %q", got)
	}
	if got := read(t, out, "_site/fonts/1-Sans.ttf"); got != "FONT" {
		t.Errorf("font = %q", got)
	}

	// Without a brand there is no stylesheet for it.
	root, out = project(t)
	if err := Build(opts(root, out)); err != nil {
		t.Fatal(err)
	}
	hasNot(t, "plain", read(t, out, "index.html"), "brand.css")
	if _, err := os.Stat(filepath.Join(out, "_site", "brand.css")); err == nil {
		t.Error("brand.css written without a brand")
	}
}

// The brand's logo stands in the navbar before the site's title, and is
// the site's icon.
func TestLogo(t *testing.T) {
	root, out := project(t)
	write(t, root, "assets/logo mark.svg", "<svg/>")
	o := opts(root, out)
	o.Logo = Logo{Light: filepath.Join(root, "assets", "logo mark.svg"), Alt: `Acme "Inc"`}
	if err := Build(o); err != nil {
		t.Fatal(err)
	}
	page := read(t, out, "dispatcher/b.html")
	has(t, "logo", page,
		`<span class="navbar-logo"><img class="site-logo" src="../_site/logo.svg" alt="Acme &#34;Inc&#34;"></span>Test Site</a>`,
		`<link rel="icon" href="../_site/logo.svg">`)
	if got := read(t, out, "_site/logo.svg"); got != "<svg/>" {
		t.Errorf("logo = %q", got)
	}

	hasNot(t, "light only", page, "logo-dark")

	// A dark variant takes the light one's place in the dark color scheme.
	root, out = project(t)
	write(t, root, "assets/light.png", "L")
	write(t, root, "assets/dark.PNG", "D")
	o = opts(root, out)
	o.Logo = Logo{Light: filepath.Join(root, "assets", "light.png"), Dark: filepath.Join(root, "assets", "dark.PNG"), Alt: "Acme"}
	if err := Build(o); err != nil {
		t.Fatal(err)
	}
	has(t, "dark", read(t, out, "index.html"),
		`<span class="navbar-logo"><img class="site-logo logo-light" src="_site/logo.png" alt="Acme"><img class="site-logo logo-dark" src="_site/logo-dark.png" alt="Acme"></span>Test Site</a>`,
		`<link rel="icon" href="_site/logo.png">`)
	if got := read(t, out, "_site/logo-dark.png"); got != "D" {
		t.Errorf("dark logo = %q", got)
	}
	has(t, "dark css", read(t, out, "_site/style.css"), ".logo-dark")

	root, out = project(t)
	if err := Build(opts(root, out)); err != nil {
		t.Fatal(err)
	}
	hasNot(t, "plain", read(t, out, "index.html"), "site-logo", `rel="icon"`)
}

// A ```{mermaid} block is drawn as a diagram; one that cannot be drawn
// stays a code block, with a warning naming its page.
func TestMermaid(t *testing.T) {
	root, out := project(t)
	write(t, root, "x/page.qmd", "---\ntitle: X Page\n---\n\n```{mermaid}\nflowchart LR\n  A[Here] --> B\n```\n\n```{mermaid}\nflowchart LR\n  A -->\n```\n")
	o := opts(root, out)
	var logs []string
	o.Log = func(f string, a ...any) { logs = append(logs, fmt.Sprintf(f, a...)) }
	if err := Build(o); err != nil {
		t.Fatal(err)
	}
	page := read(t, out, "x/page.html")
	has(t, "x/page", page, `<div class="mermaid"><svg `, ">Here</text>", `<pre class="sourceCode mermaid">`)
	if !slices.ContainsFunc(logs, func(l string) bool { return strings.Contains(l, "x/page.qmd") && strings.Contains(l, "Mermaid") }) {
		t.Errorf("no warning naming the page in %q", logs)
	}
}

// Every page ends in the footer of its topic and front matter, the home
// page in the one without either; the footer is Markdown.
func TestFooter(t *testing.T) {
	root, out := project(t)
	o := opts(root, out)
	o.Footer = func(topic string, meta map[string]any) string {
		title, _ := meta["title"].(string)
		return "*" + topic + "_" + title + "* · [Acme](https://acme.example)"
	}
	if err := Build(o); err != nil {
		t.Fatal(err)
	}
	has(t, "topic page", read(t, out, "dispatcher/b.html"),
		`<footer class="page-footer"><em>d_Page B</em> · <a href="https://acme.example">Acme</a></footer>`)
	has(t, "home", read(t, out, "index.html"), `<footer class="page-footer"><em>_</em> · `)
	has(t, "css", read(t, out, "_site/style.css"), ".page-footer")

	root, out = project(t)
	if err := Build(opts(root, out)); err != nil {
		t.Fatal(err)
	}
	hasNot(t, "none", read(t, out, "index.html"), "page-footer")
}

// A definition list renders as one: the terms bold, the definitions'
// paragraphs -- and a callout among them -- indented below them.
func TestDefinitionList(t *testing.T) {
	root, out := project(t)
	write(t, root, "x/page.qmd", "---\ntitle: X Page\n---\n\nid\n: A unique identifier\n\n  The id is auto-generated.\n\n  ::: {.callout-tip}\n  Use identifiers.\n  :::\n\nAfter.\n")
	if err := Build(opts(root, out)); err != nil {
		t.Fatal(err)
	}
	has(t, "x/page", read(t, out, "x/page.html"), "<dt>id</dt>", "<dd>A unique identifier", "<p>The id is auto-generated.</p>", `<div class="callout callout-tip">`, "</dd>\n</dl>\n<p>After.</p>")
	css := strings.Join(strings.Fields(read(t, out, "_site/style.css")), " ")
	has(t, "css", css, "dt { font-weight: bold; }", "dd { margin: 0 0 0.5em 1.6em; }")
}

// Without a title of its own, the site is named after the title of the
// root index page, and only without one after its folder (issue #153).
func TestTitleFromIndex(t *testing.T) {
	for _, c := range []struct{ name, index, want string }{
		{"front matter", "---\ntitle: Handbook\n---\n\nWelcome.\n", `class="site-title" href="index.html">Handbook</a>`},
		{"no title", "Welcome.\n", `">` + "%s</a>"},
	} {
		t.Run(c.name, func(t *testing.T) {
			root, out := project(t)
			write(t, root, "index.md", c.index)
			o := opts(root, out)
			o.Title = ""
			if err := Build(o); err != nil {
				t.Fatal(err)
			}
			want := c.want
			if strings.Contains(want, "%s") {
				want = fmt.Sprintf(want, filepath.Base(root))
			}
			has(t, "home", read(t, out, "index.html"), want)
			has(t, "page", read(t, out, "x/page.html"), strings.Replace(want, `href="index.html"`, `href="../index.html"`, 1))
		})
	}
}

// The medium logo stands above the sidebar; the navbar's small logo shows
// on pages with that sidebar only where the sidebar is off-canvas, and no
// logo shows where the page is too narrow for one (issue #152).
func TestSidebarLogo(t *testing.T) {
	root, out := project(t)
	write(t, root, "assets/small.svg", "S")
	write(t, root, "assets/medium.png", "M")
	write(t, root, "assets/medium-dark.png", "MD")
	o := opts(root, out)
	o.Logo = Logo{Light: filepath.Join(root, "assets", "small.svg"), Alt: "Acme"}
	o.SidebarLogo = Logo{Light: filepath.Join(root, "assets", "medium.png"), Dark: filepath.Join(root, "assets", "medium-dark.png"), Alt: "Acme"}
	if err := Build(o); err != nil {
		t.Fatal(err)
	}
	page := read(t, out, "dispatcher/b.html")
	side := regexp.MustCompile(`(?s)<aside id="sidebar".*?</aside>`).FindString(page)
	has(t, "sidebar", side, `<a class="sidebar-logo" href="../index.html"><img class="site-logo logo-light" src="../_site/logo-medium.png" alt="Acme"><img class="site-logo logo-dark" src="../_site/logo-medium-dark.png" alt="Acme"></a>`)
	if strings.Index(side, "sidebar-logo") > strings.Index(side, "sidebar-title") {
		t.Error("the logo is not above the sidebar's title")
	}
	has(t, "navbar", page, `<span class="navbar-logo beside-sidebar"><img class="site-logo" src="../_site/logo.svg" alt="Acme"></span>Test Site</a>`,
		`<link rel="icon" href="../_site/logo.svg">`)
	if got := read(t, out, "_site/logo-medium.png") + read(t, out, "_site/logo-medium-dark.png"); got != "MMD" {
		t.Errorf("medium logo = %q", got)
	}

	// The home page has no sidebar: the navbar shows the small logo.
	home := read(t, out, "index.html")
	has(t, "home", home, `<span class="navbar-logo"><img class="site-logo" src="_site/logo.svg" alt="Acme"></span>`)
	hasNot(t, "home", home, "sidebar-logo")

	css := read(t, out, "_site/style.css")
	has(t, "css", css, ".beside-sidebar", ".sidebar-logo", ".navbar-logo")

	// Without a medium logo, the sidebar has none and the navbar keeps its own.
	o.SidebarLogo = Logo{}
	root, out = project(t)
	o.Root, o.OutDir = root, out
	write(t, root, "assets/small.svg", "S")
	o.Logo.Light = filepath.Join(root, "assets", "small.svg")
	if err := Build(o); err != nil {
		t.Fatal(err)
	}
	page = read(t, out, "dispatcher/b.html")
	hasNot(t, "no medium", page, "sidebar-logo", "beside-sidebar")
	has(t, "no medium", page, `<span class="navbar-logo"><img class="site-logo" src="../_site/logo.svg" alt="Acme"></span>`)
}

// In a narrow window the sidebar slides in as a drawer of the window's
// height; contents longer than that scroll within it (issue #217).
func TestSidebarDrawerScrolls(t *testing.T) {
	root, out := project(t)
	if err := Build(opts(root, out)); err != nil {
		t.Fatal(err)
	}
	css := strings.Join(strings.Fields(read(t, out, "_site/style.css")), " ")
	_, drawer, _ := strings.Cut(css, ".js .sidebar {")
	drawer, _, _ = strings.Cut(drawer, "}")
	has(t, "drawer", drawer, "position: fixed;", "overflow-y: auto;")
}

// Issue #239: the website draws a callout's frame in --callout and its
// title's background, or its body's without a title, in --callout-bg, which
// a callout's color and background-color set; a callout inside another
// does not take the outer one's background.
func TestCalloutColorCSS(t *testing.T) {
	css, err := assetFS.ReadFile("assets/style.css")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"--callout-bg: initial;",
		"background: var(--callout-bg, color-mix(in srgb, var(--callout) 12%, var(--bg)));",
		".callout:not(:has(> .callout-title)) > .callout-body {\n  padding-top: 0.9em;\n  background: var(--callout-bg);",
	} {
		if !strings.Contains(string(css), want) {
			t.Errorf("style.css lacks %q", want)
		}
	}
}

// Issue #252: a figure whose identifier a heading has already is left to
// the linter; the website does not warn about it.
func TestClashIsNoWarning(t *testing.T) {
	root, out := project(t)
	write(t, root, "x/page.qmd", "---\ntitle: X Page\n---\n\n## Setup\n\n![Setup](a.png){#setup}\n")
	o := opts(root, out)
	var logs []string
	o.Log = func(f string, a ...any) { logs = append(logs, fmt.Sprintf(f, a...)) }
	if err := Build(o); err != nil {
		t.Fatal(err)
	}
	if slices.ContainsFunc(logs, func(l string) bool { return strings.Contains(l, "cannot be referenced") }) {
		t.Errorf("the site warns about the clash: %q", logs)
	}
}

// SITE 2-1-4: an image in a table cell keeps its size, and so its aspect
// ratio, however narrow the window: it does not shrink with its column, the
// table scrolls sideways instead (issue #266).
func TestTableImagesKeepTheirSize(t *testing.T) {
	root, out := project(t)
	if err := Build(opts(root, out)); err != nil {
		t.Fatal(err)
	}
	css := strings.Join(strings.Fields(read(t, out, "_site/style.css")), " ")
	has(t, "css", css, "td img, th img { max-width: none; }")
}
