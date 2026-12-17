package web

import (
	"encoding/json"
	"io/fs"
	"net/http"
	"path"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// UI.13-3: the topic list starts with the table of contents, follows the
// order it links the pages in, and names each page by its first heading.
func TestHelpTopicsFollowTheIndex(t *testing.T) {
	srv, _ := testServer(t)
	for _, lang := range helpLanguages() {
		rec := get(t, srv, "/help?lang="+lang.Code)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET /help: status %d", rec.Code)
		}
		var contents helpContents
		if err := json.Unmarshal(rec.Body.Bytes(), &contents); err != nil {
			t.Fatal(err)
		}
		if contents.Lang != lang.Code {
			t.Errorf("asked for %s, got %s", lang.Code, contents.Lang)
		}
		topics := contents.Topics
		if len(topics) < 2 || topics[0].Name != helpIndex {
			t.Fatalf("%s: topics = %+v, want the index first", lang.Code, topics)
		}
		index, err := helpPage(lang.Code, helpIndex)
		if err != nil {
			t.Fatal(err)
		}
		var linked []string
		for _, m := range helpLink.FindAllStringSubmatch(string(index), -1) {
			linked = append(linked, m[1])
		}
		for i, name := range linked {
			if i+1 >= len(topics) || topics[i+1].Name != name {
				t.Fatalf("%s: topic %d is not %s as the index links it: %+v", lang.Code, i+1, name, topics)
			}
		}
		for _, topic := range topics {
			if topic.Title == "" || strings.HasSuffix(topic.Title, ".md") {
				t.Errorf("%s: topic %s has no title of its own: %q", lang.Code, topic.Name, topic.Title)
			}
		}
	}
}

// UI.13-9: the help is in English and German, and a translation has every
// page the English help has, so no topic falls back mid-reading.
func TestHelpTranslationsAreComplete(t *testing.T) {
	var codes []string
	for _, lang := range helpLanguages() {
		codes = append(codes, lang.Code)
	}
	if !slices.Equal(codes, []string{"de", "en"}) {
		t.Fatalf("languages = %v, want de and en", codes)
	}
	en := helpNames(helpFallback)
	for _, code := range codes {
		if got := helpNames(code); !slices.Equal(got, en) {
			t.Errorf("%s has pages %v, want %v", code, got, en)
		}
	}
}

// UI.13-9: the language is picked from the browser's list by primary
// subtag, the first the help has winning; anything else gets English.
func TestHelpLangPicksFromTheBrowsersList(t *testing.T) {
	for wanted, want := range map[string]string{
		"de-DE,de;q=0.9":  "de",
		"fr-FR,de-AT,en":  "de",
		"en-US,de":        "en",
		"fr,it":           "en",
		"":                "en",
		"../en,DE":        "de",
		"de/../../server": "en",
	} {
		if got := helpLang(wanted); got != want {
			t.Errorf("helpLang(%q) = %q, want %q", wanted, got, want)
		}
	}
}

// UI.13-1, UI.13-7: a page is served as embedded, and only by plain name.
func TestHelpPageIsServedByName(t *testing.T) {
	srv, _ := testServer(t)
	for _, lang := range []string{"en", "de"} {
		rec := get(t, srv, "/help/"+lang+"/index.md")
		if rec.Code != http.StatusOK {
			t.Fatalf("GET /help/%s/index.md: status %d", lang, rec.Code)
		}
		if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/markdown") {
			t.Errorf("Content-Type = %q, want text/markdown", ct)
		}
		want, _ := helpFS.ReadFile("help/" + lang + "/index.md")
		if rec.Body.String() != string(want) {
			t.Errorf("GET /help/%s/index.md does not serve that page", lang)
		}
	}
	// A language the help is not written in gets the English page.
	en, _ := helpFS.ReadFile("help/en/index.md")
	if rec := get(t, srv, "/help/fr/index.md"); rec.Body.String() != string(en) {
		t.Errorf("GET /help/fr/index.md does not fall back to English")
	}
	for _, target := range []string{"/help/en/missing.md", "/help/en/index", "/help/en/..%2Fen.md", "/help/en/%2E%2E%2F%2E%2E%2Fhelp.go"} {
		if rec := get(t, srv, target); rec.Code != http.StatusNotFound {
			t.Errorf("GET %s: status %d, want 404", target, rec.Code)
		}
	}
}

// Every link between help pages leads to a page that exists, so the pane
// never follows a link into a 404.
func TestHelpLinksResolve(t *testing.T) {
	link := regexp.MustCompile(`\]\(([^)#:]+\.md)[^)]*\)`)
	for _, lang := range helpLanguages() {
		for _, name := range helpNames(lang.Code) {
			text, err := helpPage(lang.Code, name)
			if err != nil {
				t.Fatal(err)
			}
			for _, m := range link.FindAllStringSubmatch(string(text), -1) {
				if _, err := helpFS.ReadFile("help/" + lang.Code + "/" + m[1]); err != nil {
					t.Errorf("%s/%s links %s, which is not a help page", lang.Code, name, m[1])
				}
			}
		}
	}
}

// UI.13, UI.14: the dock carries a help pane beside the others.
func TestHelpPaneIsOffered(t *testing.T) {
	srv, _ := testServer(t)
	rec := get(t, srv, "/")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /: status %d", rec.Code)
	}
	body := rec.Body.String()
	for _, want := range []string{`id="help-pane" data-pane="help"`, `id="help"`, `id="help-lang"`} {
		if !strings.Contains(body, want) {
			t.Errorf("content does not carry %s", want)
		}
	}
}

// UI.13-8: the help is offered while no page is open, with or without a
// project.
func TestHelpPaneWithoutAPage(t *testing.T) {
	srv, err := newServer("")
	if err != nil {
		t.Fatal(err)
	}
	check := func(when, body string) {
		t.Helper()
		for _, want := range []string{`id="help-pane" data-pane="help"`, `id="dock"`, `class="edit-form editor-placeholder"`} {
			if !strings.Contains(body, want) {
				t.Errorf("%s: page does not carry %s", when, want)
			}
		}
	}
	check("no project", get(t, srv, "/").Body.String())
	srv, _ = testServer(t)
	check("no page", get(t, srv, "/").Body.String())
}

// helpTitle falls back to the page's name when it has no heading.
func TestHelpTitle(t *testing.T) {
	if got := helpTitle("intro\n# The tree \n", "tree.md"); got != "The tree" {
		t.Errorf("helpTitle = %q", got)
	}
	if got := helpTitle("no heading", "tree.md"); got != "tree" {
		t.Errorf("helpTitle = %q", got)
	}
}

// Issue #165: the help opens its topics with a quickstart: concise
// how-tos for installing, opening and creating a project, and folio's
// Markdown extensions.
func TestHelpHasAQuickstart(t *testing.T) {
	for _, lang := range helpLanguages() {
		topics, err := helpTopics(lang.Code)
		if err != nil {
			t.Fatal(err)
		}
		if len(topics) < 2 || topics[1].Name != "quickstart.md" {
			t.Errorf("%s: the quickstart is not the first topic: %+v", lang.Code, topics)
		}
		page, err := helpPage(lang.Code, "quickstart.md")
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range []string{"folio init", "folio web", "::: ", "]{.", "callout-", "[](#", "{width=", "\n: "} {
			if !strings.Contains(string(page), want) {
				t.Errorf("%s: the quickstart does not show %q", lang.Code, want)
			}
		}
	}
}

// Each feature is explained where a user looks for it, in every language.
func TestHelpCoversTheFeatures(t *testing.T) {
	want := map[string][]string{
		"projects.md": {"--browser", "Update", "token"},
		"tree.md":     {"🔖", "🆕", "🗑️", "*", "status: new", "bookmarked: true"},
		"panes.md":    {"Bookmarks"},
		"editor.md":   {"🔖", "Spellcheck"},
		"preview.md":  {"[](#", "{{"},
		"render.md":   {"Draft"},
		"git.md":      {"Sync"},
		"commands.md": {"folio init", "folio preview", "--draft", "--browser"},
	}
	for _, lang := range helpLanguages() {
		for name, terms := range want {
			page, err := helpPage(lang.Code, name)
			if err != nil {
				t.Fatal(err)
			}
			for _, term := range terms {
				if !strings.Contains(string(page), term) {
					t.Errorf("%s/%s does not mention %q", lang.Code, name, term)
				}
			}
		}
	}
	// A 🚧 comes from a ==TODO== in the page; no front matter key sets it.
	for _, lang := range helpLanguages() {
		if page, _ := helpPage(lang.Code, "tree.md"); strings.Contains(string(page), "todo: true") {
			t.Errorf("%s/tree.md names todo: true, which marks nothing", lang.Code)
		}
	}
}

// The YAML the help shows is block style, as folio writes it (issue #285):
// users copy it into their files. config-cue.md shows CUE, not YAML.
func TestHelpYAMLIsBlockStyle(t *testing.T) {
	flow := regexp.MustCompile(`(:|^\s*#?\s*-)\s*[\[{][^\]}]`)
	yamlKey := regexp.MustCompile(`^[a-z][\w-]*: `)
	span := regexp.MustCompile("`([^`]+)`")
	pages, _ := fs.Glob(helpFS, "help/*/*.md")
	for _, p := range pages {
		if path.Base(p) == "config-cue.md" {
			continue
		}
		b, _ := helpFS.ReadFile(p)
		fence := ""
		for i, l := range strings.Split(string(b), "\n") {
			if f, ok := strings.CutPrefix(strings.TrimSpace(l), "```"); ok {
				fence = map[bool]string{true: "", false: f}[fence != ""]
				continue
			}
			switch {
			case fence == "yaml" && flow.MatchString(l):
				t.Errorf("%s:%d: flow style in YAML: %s", p, i+1, l)
			case fence == "":
				for _, m := range span.FindAllStringSubmatch(l, -1) {
					if yamlKey.MatchString(m[1]) && flow.MatchString(m[1]) {
						t.Errorf("%s:%d: flow style in YAML: `%s`", p, i+1, m[1])
					}
				}
			}
		}
	}
}
