package project

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// writeFixture creates a Quarto project resembling the reference example:
//
//	index.qmd            (order 1)
//	chapter1/index.qmd   (order 2)
//	chapter2/index.qmd   (order 3)
//	chapter2/second.qmd  (order 1)
//	chapter2/third.qmd   (order 2)
//	chapter2/fourth.qmd  (no order)
//	chapter3.qmd         (order 4)
//	chapter3/another.qmd     (order 1)
//	chapter3/yet-another.qmd (order 2)
//	chapter3/deep/index.qmd  (order 3)
//	chapter3/deep/leaf.qmd   (order 1)
func writeFixture(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	pages := map[string]string{
		"index.qmd":                "---\ntitle: Home\norder: 1\n---\n# Home\n",
		"chapter1/index.qmd":       "---\ntitle: Chapter 1\norder: 2\n---\n# One\n",
		"chapter2/index.qmd":       "---\ntitle: Chapter 2\norder: 3\n---\n# Two\n",
		"chapter2/second.qmd":      "---\ntitle: Second\norder: 1\n---\n# Second\n\n## Detail\n",
		"chapter2/third.qmd":       "---\ntitle: Third\norder: 2\n---\n# Third\n",
		"chapter2/fourth.qmd":      "---\ntitle: Fourth\n---\n# Fourth\n",
		"chapter3.qmd":             "---\ntitle: Chapter 3\norder: 4\n---\n# Three\n",
		"chapter3/another.qmd":     "---\ntitle: Another\norder: 1\n---\n# Another\n",
		"chapter3/yet-another.qmd": "---\ntitle: Yet Another\norder: 2\n---\n# Yet Another\n",
		"chapter3/deep/index.qmd":  "---\ntitle: Deep\norder: 3\n---\n# Deep\n",
		"chapter3/deep/leaf.qmd":   "---\ntitle: Leaf\norder: 1\n---\n# Leaf\n",
	}
	for name, content := range pages {
		p := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func paths(pages []*Page) []string {
	var out []string
	for _, p := range pages {
		out = append(out, p.Path)
	}
	return out
}

func TestLoadTree(t *testing.T) {
	tree, err := Load(writeFixture(t))
	if err != nil {
		t.Fatal(err)
	}

	wantRoot := []string{"index.qmd", "chapter1/index.qmd", "chapter2/index.qmd", "chapter3.qmd"}
	if got := paths(tree.Pages); !reflect.DeepEqual(got, wantRoot) {
		t.Fatalf("root pages = %v, want %v", got, wantRoot)
	}

	ch2 := tree.Pages[2]
	wantCh2 := []string{"chapter2/second.qmd", "chapter2/third.qmd", "chapter2/fourth.qmd"}
	if got := paths(ch2.Children); !reflect.DeepEqual(got, wantCh2) {
		t.Fatalf("chapter2 children = %v, want %v", got, wantCh2)
	}
	if ch2.Children[2].Order != nil {
		t.Errorf("fourth.qmd should be unordered")
	}
	if ch2.Children[0].Order == nil || *ch2.Children[0].Order != 1 {
		t.Errorf("second.qmd order = %v, want 1", ch2.Children[0].Order)
	}

	ch3 := tree.Pages[3]
	wantCh3 := []string{"chapter3/another.qmd", "chapter3/yet-another.qmd", "chapter3/deep/index.qmd"}
	if got := paths(ch3.Children); !reflect.DeepEqual(got, wantCh3) {
		t.Fatalf("chapter3 children = %v, want %v", got, wantCh3)
	}
	deep := ch3.Children[2]
	if got := paths(deep.Children); !reflect.DeepEqual(got, []string{"chapter3/deep/leaf.qmd"}) {
		t.Fatalf("deep children = %v", got)
	}

	if tree.Pages[0].Title != "Home" {
		t.Errorf("title = %q, want Home", tree.Pages[0].Title)
	}
}

// A page marked `draft: true` is loaded like any other -- it is in the
// project and the tree lists it -- but carries the flag the UI greys it by.
func TestLoadMarksDrafts(t *testing.T) {
	root := t.TempDir()
	os.WriteFile(filepath.Join(root, "wip.qmd"),
		[]byte("---\ntitle: WIP\norder: 1\ndraft: true\n---\n# WIP\n"), 0o644)
	os.WriteFile(filepath.Join(root, "done.qmd"),
		[]byte("---\ntitle: Done\norder: 2\n---\n# Done\n"), 0o644)
	tree, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}
	if got := paths(tree.Pages); !reflect.DeepEqual(got, []string{"wip.qmd", "done.qmd"}) {
		t.Fatalf("pages = %v, want [wip.qmd done.qmd]", got)
	}
	if !tree.Pages[0].Draft {
		t.Error("wip.qmd is a draft but is not marked as one")
	}
	if tree.Pages[1].Draft {
		t.Error("done.qmd is marked as a draft")
	}
}

func TestLoadTitleFallback(t *testing.T) {
	root := t.TempDir()
	os.WriteFile(filepath.Join(root, "untitled.qmd"), []byte("body\n"), 0o644)
	tree, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}
	if got := tree.Pages[0].Title; got != "untitled" {
		t.Errorf("fallback title = %q, want %q", got, "untitled")
	}
}

// The tree leaves out what folio.yml's ignore patterns name, here "_" and
// "." directories at any depth (issue #181), and the project's top-level
// assets directory; an assets directory further down is an ordinary
// folder. Without the setting, only the output and .git are left out.
func TestLoadSkipsIgnoredAndAssetsDirs(t *testing.T) {
	root := t.TempDir()
	for _, d := range []string{"_book", ".folio", "assets", "real/_entwurf", "real/.hidden", "_output/web", ".git"} {
		os.MkdirAll(filepath.Join(root, d), 0o755)
		os.WriteFile(filepath.Join(root, d, "x.qmd"), []byte("x\n"), 0o644)
	}
	os.WriteFile(filepath.Join(root, "real.qmd"), []byte("x\n"), 0o644)
	tree, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{".folio/x.qmd", "_book/x.qmd", "real/_entwurf/x.qmd"} {
		if tree.Find(p) == nil {
			t.Errorf("without a setting, %s is missing", p)
		}
	}
	for _, p := range []string{"_output/web/x.qmd", ".git/x.qmd"} {
		if tree.Find(p) != nil {
			t.Errorf("%s is in the tree", p)
		}
	}
	os.WriteFile(filepath.Join(root, "folio.yml"), []byte("ignore: [\"_*/\", \".*/\"]\n"), 0o644)
	tree, err = Load(root)
	if err != nil {
		t.Fatal(err)
	}
	if got := paths(tree.Pages); !reflect.DeepEqual(got, []string{"real.qmd"}) {
		t.Errorf("pages = %v, want [real.qmd]", got)
	}
	if got := tree.Find("real.qmd"); got == nil || len(got.Children) != 0 {
		t.Errorf("real.qmd = %+v, want no children", got)
	}

	os.MkdirAll(filepath.Join(root, "real", "assets"), 0o755)
	os.WriteFile(filepath.Join(root, "real", "assets", "x.qmd"), []byte("x\n"), 0o644)
	tree, err = Load(root)
	if err != nil {
		t.Fatal(err)
	}
	if tree.Find("real/assets/x.qmd") == nil {
		t.Error("a page in a nested assets folder is missing from the tree")
	}
}

func TestFind(t *testing.T) {
	tree, err := Load(writeFixture(t))
	if err != nil {
		t.Fatal(err)
	}
	p := tree.Find("chapter3/deep/leaf.qmd")
	if p == nil || p.Title != "Leaf" {
		t.Fatalf("Find returned %+v", p)
	}
	if tree.Find("nope.qmd") != nil {
		t.Error("Find(nope.qmd) should be nil")
	}
	if !strings.HasSuffix(tree.Find("chapter3.qmd").Dir, "chapter3") {
		t.Errorf("chapter3.qmd Dir = %q, want chapter3", tree.Find("chapter3.qmd").Dir)
	}
}

func TestLoadMarkdownPages(t *testing.T) {
	root := t.TempDir()
	files := map[string]string{
		"index.md":      "---\ntitle: Home\norder: 1\n---\n",
		"a/index.md":    "---\norder: 2\n---\nbody\n",
		"a/leaf.md":     "---\norder: 1\n---\nbody\n",
		"b.md":          "---\norder: 3\n---\nbody\n",
		"b/child.qmd":   "---\norder: 1\n---\nbody\n",
		"c_FW/index.md": "---\norder: 4\n---\nbody\n",
		"c_FW/kid.qmd":  "---\norder: 1\n---\nbody\n",
		"plain-name.md": "body\n",
		"_hidden.md":    "body\n",
		"notes.txt":     "no\n",
		"folio.yml":     "ignore: [_hidden.md]\n",
	}
	for rel, body := range files {
		p := filepath.Join(root, filepath.FromSlash(rel))
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	tree := load(t, root)
	if tree.Find("_hidden.md") != nil || tree.Find("notes.txt") != nil {
		t.Error("ignored files loaded")
	}
	a := tree.Find("a/index.md")
	if a == nil || a.Dir != "a" || a.Title != "a" || len(a.Children) != 1 {
		t.Fatalf("a/index.md = %+v", a)
	}
	if home := tree.Find("index.md"); home == nil || home.Dir != "" {
		t.Errorf("root index.md = %+v", home)
	}
	b := tree.Find("b.md")
	if b == nil || b.Dir != "b" || b.Title != "b" || len(b.Children) != 1 || b.Children[0].Path != "b/child.qmd" {
		t.Fatalf("b.md = %+v", b)
	}
	if p := tree.Find("plain-name.md"); p == nil || p.Title != "plain-name" {
		t.Errorf("plain-name.md = %+v", p)
	}
	c := tree.Find("c_FW/index.md")
	if c == nil || c.Marker != markerFW || c.Children[0].Marker != markerFW {
		t.Errorf("c_FW = %+v", c)
	}
	if tree.Find("a/leaf.md").Marker != "" {
		t.Error("unexpected marker")
	}
}

// The root index page is the home page: the tree lists it first, whatever
// its order says, and it needs none (issue #96).
func TestLoadPutsTheHomePageFirst(t *testing.T) {
	root := t.TempDir()
	for name, body := range map[string]string{
		"index.md":       "# Home\n",
		"book/index.md":  "---\norder: 1\n---\n# Book\n",
		"other/index.md": "---\norder: 2\n---\n# Other\n",
	} {
		writeTestFile(t, root, name, body)
	}
	tree := load(t, root)
	if got := paths(tree.Pages); !reflect.DeepEqual(got, []string{"index.md", "book/index.md", "other/index.md"}) {
		t.Fatalf("root = %v", got)
	}
	if !tree.Pages[0].Home || tree.Pages[1].Home {
		t.Error("want only the root index marked as the home page")
	}
}

// A page whose headings would go beyond h6 in print, at its tree level, is
// marked, and so are the pages above it (issue #96). Below a chapter, each
// level of the tree adds one to a heading's level.
func TestLoadMarksHeadingsTooDeep(t *testing.T) {
	root := t.TempDir()
	for name, body := range map[string]string{
		"book/index.md":     "---\norder: 1\n---\n# Book\n",
		"book/s/index.md":   "---\norder: 1\n---\n# Section\n\n###### Six\n",
		"book/s/c/index.md": "---\norder: 1\n---\n# Chapter\n\n###### Six\n",
		"book/s/c/fine.md":  "---\norder: 1\n---\n# Fine\n\n##### Five\n",
		"book/s/c/deep.md":  "---\norder: 2\n---\n# Deep\n\n###### Six\n\n```\n####### not a heading\n```\n",
		"book/s/c/code.md":  "---\norder: 3\n---\n# Code\n\n```\n###### in code\n```\n",
		"book/s/other.md":   "---\norder: 2\n---\n# Other\n",
	} {
		writeTestFile(t, root, name, body)
	}
	tree := load(t, root)
	for path, want := range map[string]bool{
		"book/index.md": true, "book/s/index.md": true, "book/s/c/index.md": true,
		"book/s/c/deep.md": true, "book/s/c/fine.md": false, "book/s/c/code.md": false, "book/s/other.md": false,
	} {
		p := tree.Find(path)
		if got := p.TooDeep != ""; got != want {
			t.Errorf("%s: marked = %v (%q), want %v", path, got, p.TooDeep, want)
		}
	}
	if got := tree.Find("book/s/c/deep.md").TooDeep; !strings.Contains(got, "h7") {
		t.Errorf("tooltip %q does not name the level", got)
	}
}

func writeTestFile(t *testing.T, root, name, body string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// The tree leaves out the asset folders folio.yml names (issue #209)
// instead of the default assets folder.
func TestLoadSkipsConfiguredAssetsDirs(t *testing.T) {
	root := t.TempDir()
	for _, d := range []string{"assets", "media", "static/css"} {
		os.MkdirAll(filepath.Join(root, d), 0o755)
		os.WriteFile(filepath.Join(root, d, "x.qmd"), []byte("x\n"), 0o644)
	}
	os.WriteFile(filepath.Join(root, "folio.yml"), []byte("assets: {base: media, styles: /static/css}\n"), 0o644)
	tree, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}
	if tree.Find("assets/x.qmd") == nil {
		t.Error("assets is no asset folder of the project, but missing from the tree")
	}
	for _, p := range []string{"media/x.qmd", "static/css/x.qmd"} {
		if tree.Find(p) != nil {
			t.Errorf("%s is in the tree", p)
		}
	}
}
