package config

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func project(t *testing.T, yml string, folders ...string) string {
	t.Helper()
	root := t.TempDir()
	for _, f := range folders {
		os.MkdirAll(filepath.Join(root, f), 0o755)
		os.WriteFile(filepath.Join(root, f, "index.qmd"), []byte("# x\n"), 0o644)
	}
	if yml != "" {
		os.WriteFile(filepath.Join(root, FileName), []byte(yml), 0o644)
	}
	return root
}

func TestDefaults(t *testing.T) {
	// Without an ignore setting nothing is left out (issue #181), but the
	// output and .git are.
	root := project(t, "", "b", "a", "_under", "assets", "_output/web", ".git")
	os.Remove(filepath.Join(root, "assets", "index.qmd"))
	c, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}
	if got := c.Topics.Names(); !slices.Equal(got, []string{"_under", "a", "b"}) {
		t.Errorf("topics %q", got)
	}
	if got := c.Formats.Names(); !slices.Equal(got, []string{"web"}) {
		t.Errorf("formats %q", got)
	}
	if c.Output != "_output" || len(c.Audiences) != 1 {
		t.Errorf("output %q audiences %v", c.Output, c.Audiences.Names())
	}
}

// A tree without folio.yml that has no top-level topic folders is
// rendered whole, as one topic, to every output type (issue #131).
func TestDefaultsForALooseTree(t *testing.T) {
	for name, files := range map[string][]string{
		"no folders": {"index.md", "other.md"},
		"neither":    {"notes.md"},
	} {
		t.Run(name, func(t *testing.T) {
			root := filepath.Join(t.TempDir(), "notes")
			for _, f := range files {
				os.MkdirAll(filepath.Dir(filepath.Join(root, f)), 0o755)
				os.WriteFile(filepath.Join(root, f), []byte("# x\n"), 0o644)
			}
			c, err := Load(root)
			if err != nil {
				t.Fatal(err)
			}
			if len(c.Topics) != 1 || c.Topics[0].Name != "notes" || c.Topics[0].Value.Folder != "." {
				t.Errorf("topics %+v", c.Topics)
			}
			var types []string
			for _, f := range c.Formats {
				types = append(types, f.Value.Type...)
			}
			if want := []string{TypeHTML, TypeDOCX, TypePDF}; !slices.Equal(types, want) {
				t.Errorf("types %q, want %q", types, want)
			}
		})
	}
}

// A topic named after the folder must still be a usable name.
func TestDefaultsForALooseTreeNamedAll(t *testing.T) {
	root := filepath.Join(t.TempDir(), "all")
	os.MkdirAll(root, 0o755)
	os.WriteFile(filepath.Join(root, "notes.md"), []byte("# x\n"), 0o644)
	c, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}
	if n := c.Topics.Names(); len(n) != 1 || n[0] == "all" {
		t.Errorf("topics %q", n)
	}
}

// folio.yml decides the layout; the fallback never overrides it.
func TestConfiguredProjectGetsNoFallback(t *testing.T) {
	root := project(t, "title: x\n", "a")
	c, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}
	if got := c.Topics.Names(); !slices.Equal(got, []string{"a"}) || len(c.Formats) != 1 {
		t.Errorf("topics %q formats %q", got, c.Formats.Names())
	}
}

func TestLoadKeepsOrderAndRejectsTypos(t *testing.T) {
	root := project(t, `
formats:
  zeta: {type: docx}
  alpha: {type: [docx, pdf], toc: true}
audiences: [std, pol]
topics:
  t1: {folder: one}
`, "one")
	c, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}
	if got := c.Formats.Names(); !slices.Equal(got, []string{"zeta", "alpha"}) {
		t.Errorf("order lost: %q", got)
	}
	if f, _ := c.Formats.Get("alpha"); !f.Has(TypePDF) || !f.TOC {
		t.Errorf("alpha %+v", f)
	}
	for name, yml := range map[string]string{
		"unknown key":      "formatz: {}\n",
		"unknown type":     "formats: {x: {type: pptx}}\n",
		"html mixed":       "formats: {x: {type: [html, docx]}}\n",
		"css on document":  "formats: {x: {type: docx, css: [a.css]}}\n",
		"unknown audience": "topics: {one: {audiences: [fw]}}\n",
		"duplicate":        "topics:\n  one:\n  one:\n",
	} {
		os.WriteFile(filepath.Join(root, FileName), []byte(yml), 0o644)
		if _, err := Load(root); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestKeep(t *testing.T) {
	root := project(t, `
formats:
  handout: {type: docx, show: [explanation]}
  slides:  {type: docx, show: [slide-only]}
audiences:
  std:
  pol: {show: [behoerde]}
  fw:  {show: [behoerde]}
`, "a")
	c, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}
	sels, err := c.Expand(Request{Formats: []string{"handout"}, Audiences: []string{"pol"}})
	if err != nil {
		t.Fatal(err)
	}
	s := sels[0]
	for classes, want := range map[string]bool{
		"":                     true,
		"unrelated":            true,
		"explanation":          true,
		"slide-only":           false,
		"pol":                  true,
		"fw":                   false,
		"behoerde":             true,
		"explanation pol":      true,
		"explanation fw":       false,
		"slide-only pol":       false,
		"fw pol":               true,
		"explanation tutorial": true,
	} {
		if got := s.Keep(strings.Fields(classes)); got != want {
			t.Errorf("Keep(%q) = %v, want %v", classes, got, want)
		}
	}
}

// A format's section_prefix and chapter_prefix turn on "Part n" and
// "Chapter n" before section and chapter titles, in the project's
// language: the user's own words from config.cue, else folio's
// (issue #96).
func TestPrefixes(t *testing.T) {
	root := project(t, `
lang: de-AT
formats:
  book:  {type: pdf, section_prefix: true, chapter_prefix: true}
  plain: {type: pdf}
`, "a")
	c, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}
	prefixes := func() map[string][2]string {
		sels, err := c.Expand(Request{})
		if err != nil {
			t.Fatal(err)
		}
		out := map[string][2]string{}
		for _, s := range sels {
			sec, ch := s.Prefixes()
			out[s.Format.Name] = [2]string{sec, ch}
		}
		return out
	}
	if got := prefixes(); got["book"] != [2]string{"Teil", "Kapitel"} || got["plain"] != [2]string{} {
		t.Errorf("prefixes = %v", got)
	}
	c.Strings = map[string]map[string]string{"de": {"chapter_prefix": "Kap."}}
	if got := prefixes(); got["book"] != [2]string{"Teil", "Kap."} {
		t.Errorf("with own strings, prefixes = %v", got)
	}
	c.Lang = "fr"
	if got := prefixes(); got["book"] != [2]string{"Part", "Chapter"} {
		t.Errorf("in a language folio does not know, prefixes = %v", got)
	}
}

func TestAllTopic(t *testing.T) {
	root := project(t, `
formats:
  handout: {type: docx}
  web: {type: html}
audiences: [pol, fw]
topics:
  a: {formats: [handout], audiences: [pol]}
  b: {formats: [handout]}
  all: {formats: [web]}
`, "a", "b")
	c, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}
	topicNames := func(s Selection) []string {
		var out []string
		for _, t := range s.Topics {
			out = append(out, t.Name)
		}
		return out
	}
	for _, topics := range [][]string{nil, {"all"}} {
		sels, err := c.Expand(Request{Topics: topics})
		if err != nil {
			t.Fatalf("%q: %v", topics, err)
		}
		var docs []string
		for _, s := range sels {
			if s.Format.IsWeb() {
				if got := topicNames(s); !slices.Equal(got, []string{"a", "b"}) {
					t.Errorf("%q: site %s has topics %q", topics, s.Audience.Name, got)
				}
			} else {
				docs = append(docs, s.Topic.Name+"-"+s.Audience.Name)
			}
		}
		if want := []string{"a-pol", "b-pol", "b-fw"}; !slices.Equal(docs, want) {
			t.Errorf("%q: documents %q, want %q", topics, docs, want)
		}
	}
	sels, err := c.Expand(Request{Topics: []string{"b"}, Formats: []string{"web"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(sels) != 2 || !slices.Equal(topicNames(sels[0]), []string{"b"}) {
		t.Errorf("a site for topic b only: %d selections, topics %q", len(sels), topicNames(sels[0]))
	}
}

func TestPaths(t *testing.T) {
	root := project(t, `
vars: {org: LS}
formats:
  handout: {type: docx, file: "{org}_{topic}{suffix}", template: "tpl/{audience}.docx"}
  web: {type: html, css: ["styles/{audience}.scss"]}
audiences:
  std: {vars: {suffix: ""}}
  pol: {vars: {suffix: _POL}}
topics:
  calltaker: {cover: "covers/{topic}{suffix}.png", folder: a}
`, "a")
	c, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}
	sels, err := c.Expand(Request{Audiences: []string{"pol"}})
	if err != nil {
		t.Fatal(err)
	}
	var doc, web Selection
	for _, s := range sels {
		if s.Format.IsWeb() {
			web = s
		} else {
			doc = s
		}
	}
	stem, _ := doc.FileStem()
	cover, _ := doc.Cover()
	tpl, _ := doc.Template()
	dir, _ := doc.OutputDir()
	wdir, _ := web.OutputDir()
	css, _ := web.Stylesheets()
	if len(css) != 1 || css[0] != filepath.Join(root, "styles", "pol.scss") {
		t.Errorf("css %q", css)
	}
	if stem != "LS_calltaker_POL" ||
		cover != filepath.Join(root, "covers", "calltaker_POL.png") ||
		tpl != filepath.Join(root, "tpl", "pol.docx") ||
		dir != filepath.Join(root, "_output", "handout") ||
		wdir != filepath.Join(root, "_output", "web-pol") {
		t.Errorf("stem %q cover %q tpl %q dir %q web %q", stem, cover, tpl, dir, wdir)
	}
	if s, err := Interpolate("{a} {nope}", map[string]string{"a": "A"}); err == nil || s != "A {nope}" {
		t.Errorf("undefined placeholder: %q, %v", s, err)
	}
	// {{name}}, as in the content, is a placeholder too (issue #115).
	if s, err := Interpolate("{{a}} {{ m.v }} {a} {{nope}}", map[string]string{"a": "A", "m.v": "1.3"}); err == nil || s != "A 1.3 A {{nope}}" {
		t.Errorf("double braces: %q, %v", s, err)
	}
}

// A project still configured for Quarto must not be rendered on the
// defaults: that would silently produce something else.
func TestOldQuartoConfigWithoutQmYmlIsAnError(t *testing.T) {
	root := project(t, "", "a")
	os.WriteFile(filepath.Join(root, "_quarto-topic-a.yml"), []byte("{}\n"), 0o644)
	_, err := Load(root)
	if err == nil || !strings.Contains(err.Error(), "folio migrate") || !strings.Contains(err.Error(), "_quarto-topic-a.yml") {
		t.Fatalf("err = %v", err)
	}
	// Once folio.yml exists, the old files no longer matter.
	os.WriteFile(filepath.Join(root, FileName), []byte("title: x\n"), 0o644)
	if _, err := Load(root); err != nil {
		t.Fatal(err)
	}
}

// A project still configured by the legacy qm.yml is read from it, and
// folio.yml wins when both are there.
func TestLoadLegacyFileName(t *testing.T) {
	root := project(t, "", "one", "two")
	os.Remove(filepath.Join(root, FileName))
	os.WriteFile(filepath.Join(root, LegacyFileName), []byte("title: Old\n"), 0o644)
	c, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}
	if c.Title != "Old" || filepath.Base(c.Path) != LegacyFileName {
		t.Errorf("legacy: title %q path %q", c.Title, c.Path)
	}
	os.WriteFile(filepath.Join(root, FileName), []byte("title: New\n"), 0o644)
	if c, err = Load(root); err != nil {
		t.Fatal(err)
	}
	if c.Title != "New" || filepath.Base(c.Path) != FileName {
		t.Errorf("both: title %q path %q", c.Title, c.Path)
	}
}

// The web section says where `folio web` listens for this project; left
// out, it is localhost:8199, and a port that is no port is refused.
func TestWebSection(t *testing.T) {
	c, err := Load(project(t, "", "a"))
	if err != nil {
		t.Fatal(err)
	}
	if c.Web != DefaultWeb || c.Web != (Web{BaseURL: "localhost", Port: 8199}) {
		t.Errorf("web = %+v, want localhost:8199", c.Web)
	}
	c, err = Load(project(t, "web:\n  baseurl: 0.0.0.0\n  port: 8200\n", "a"))
	if err != nil {
		t.Fatal(err)
	}
	if c.Web != (Web{BaseURL: "0.0.0.0", Port: 8200}) {
		t.Errorf("web = %+v, want what was written", c.Web)
	}
	c, err = Load(project(t, "web: {port: 8300}\n", "a"))
	if err != nil || c.Web != (Web{BaseURL: "localhost", Port: 8300}) {
		t.Errorf("web = %+v, %v; want the default host with the port written", c.Web, err)
	}
	for _, bad := range []string{"web: {port: 70000}\n", "web: {port: -1}\n", "web: {port: x}\n", "web: {host: a}\n"} {
		if _, err := Load(project(t, bad, "a")); err == nil {
			t.Errorf("%q was accepted", bad)
		}
	}
}

// The preview section says where `folio preview` listens for this project,
// as the web section does for `folio web`; left out, it is localhost:8198.
func TestPreviewSection(t *testing.T) {
	c, err := Load(project(t, "", "a"))
	if err != nil {
		t.Fatal(err)
	}
	if c.Preview != DefaultPreview || c.Preview != (Web{BaseURL: "localhost", Port: 8198}) {
		t.Errorf("preview = %+v, want localhost:8198", c.Preview)
	}
	c, err = Load(project(t, "preview:\n  baseurl: 0.0.0.0\n  port: 8300\nweb: {port: 8200}\n", "a"))
	if err != nil {
		t.Fatal(err)
	}
	if c.Preview != (Web{BaseURL: "0.0.0.0", Port: 8300}) || c.Web != (Web{BaseURL: "localhost", Port: 8200}) {
		t.Errorf("preview = %+v, web = %+v; want each as written", c.Preview, c.Web)
	}
	for _, bad := range []string{"preview: {port: 70000}\n", "preview: {port: -1}\n", "preview: {port: x}\n", "preview: {host: a}\n"} {
		if _, err := Load(project(t, bad, "a")); err == nil {
			t.Errorf("%q was accepted", bad)
		}
	}
}

// A folder or file whose name ends in another audience's audience-template
// is not part of the selected audience's render.
func TestExcludes(t *testing.T) {
	root := project(t, `
vars: {audience-template: ""}
audiences:
  std:
  abc: {vars: {audience-template: _ABC}}
  dev: {vars: {audience-template: _DEV}}
`, "a")
	c, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}
	for aud, want := range map[string]map[string]bool{
		"std": {"chapter1": false, "chapter1_ABC": true, "page_DEV": true, "chapter1_abc": true},
		"abc": {"chapter1": false, "chapter1_ABC": false, "page_DEV": true},
		"dev": {"chapter1": false, "chapter1_ABC": true, "page_DEV": false},
	} {
		sels, err := c.Expand(Request{Audiences: []string{aud}})
		if err != nil {
			t.Fatal(err)
		}
		for name, w := range want {
			if got := sels[0].Excludes(name); got != w {
				t.Errorf("%s: Excludes(%q) = %v, want %v", aud, name, got, w)
			}
		}
	}
}

// A website of every topic links the project's assets/styles/folio/all.css,
// or all.scss, after the format's own stylesheets; a site of fewer topics
// does not (#89).
func TestAllTopicsSiteLinksAllCSS(t *testing.T) {
	root := project(t, "formats:\n  web: {type: html, css: [site.css]}\n", "a", "b")
	c, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}
	css := func(topics ...string) []string {
		t.Helper()
		sels, err := c.Expand(Request{Topics: topics})
		if err != nil {
			t.Fatal(err)
		}
		got, err := sels[0].Stylesheets()
		if err != nil {
			t.Fatal(err)
		}
		for i, p := range got {
			got[i], _ = filepath.Rel(root, p)
			got[i] = filepath.ToSlash(got[i])
		}
		return got
	}
	if got := css(AllTopics); !slices.Equal(got, []string{"site.css"}) {
		t.Errorf("without all.css: %q", got)
	}
	dir := filepath.Join(root, "assets", "styles", "folio")
	os.MkdirAll(dir, 0o755)
	os.WriteFile(filepath.Join(dir, "all.scss"), []byte("/* all */"), 0o644)
	for _, topics := range [][]string{{AllTopics}, nil} {
		if got := css(topics...); !slices.Equal(got, []string{"site.css", "assets/styles/folio/all.scss"}) {
			t.Errorf("topics %q with all.scss: %q", topics, got)
		}
	}
	os.WriteFile(filepath.Join(dir, "all.css"), []byte("/* all */"), 0o644)
	if got := css(AllTopics); !slices.Equal(got, []string{"site.css", "assets/styles/folio/all.css"}) {
		t.Errorf("with all.css and all.scss: %q", got)
	}
	if got := css("a"); !slices.Equal(got, []string{"site.css"}) {
		t.Errorf("site of topic a: %q", got)
	}
}

// A website's page footer is its format's, else the project's.
func TestFooter(t *testing.T) {
	root := project(t, `
footer: "{topic} · {date}"
formats:
  web:  {type: html}
  own:  {type: html, footer: "© Acme"}
`, "a")
	c, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}
	sels, err := c.Expand(Request{})
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, s := range sels {
		got[s.Format.Name] = s.Footer()
	}
	if got["web"] != "{topic} · {date}" || got["own"] != "© Acme" {
		t.Errorf("footers = %q", got)
	}
}

// A format's dir replaces the output directory, it is not appended to it
// (issue #211): project-relative, or absolute.
func TestOutputDirReplacesOutput(t *testing.T) {
	abs := filepath.Join(t.TempDir(), "elsewhere")
	root := project(t, `
formats:
  web: {type: html}
  site: {type: html, dir: "public/{audience}"}
  print: {type: pdf, dir: "`+filepath.ToSlash(abs)+`"}
audiences: {std: {}, pol: {}}
topics:
  a: {}
`, "a")
	c, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}
	sels, err := c.Expand(Request{Audiences: []string{"pol"}})
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"web":   filepath.Join(root, "_output", "web-pol"),
		"site":  filepath.Join(root, "public", "pol"),
		"print": abs,
	}
	for _, s := range sels {
		if dir, err := s.OutputDir(); err != nil || dir != want[s.Format.Name] {
			t.Errorf("%s: dir %q, %v, want %q", s.Format.Name, dir, err, want[s.Format.Name])
		}
	}
}

// OutputDirs lists every directory folio writes into (issue #254): the
// output directory and each selection's own.
func TestOutputDirs(t *testing.T) {
	root := project(t, `
output: out
formats:
  web: {type: html}
  site: {type: html, dir: "public/{audience}"}
audiences: {std: {}, pol: {}}
topics:
  a: {}
`, "a")
	c, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}
	got := c.OutputDirs()
	want := []string{"out", "out/web-std", "out/web-pol", "public/std", "public/pol"}
	for i := range want {
		want[i] = filepath.Join(root, filepath.FromSlash(want[i]))
	}
	if !slices.Equal(got, want) {
		t.Errorf("OutputDirs = %q, want %q", got, want)
	}
}

// Issue #255: `subpages` is a website's; a document lists its subpages as
// chapters.
func TestSubpagesIsForWebsites(t *testing.T) {
	root := project(t, "formats:\n  web: {type: html, subpages: true}\ntopics:\n  a: {}\n", "a")
	c, err := Load(root)
	if err != nil || !c.Formats[0].Value.Subpages {
		t.Fatalf("Load: %v, %+v", err, c)
	}
	root = project(t, "formats:\n  docx: {subpages: true}\ntopics:\n  a: {}\n", "a")
	if _, err := Load(root); err == nil || !strings.Contains(err.Error(), "subpages") {
		t.Errorf("Load = %v, want an error about subpages", err)
	}
}
