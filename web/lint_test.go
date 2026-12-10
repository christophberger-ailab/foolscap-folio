package web

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Issue #252: the Lint pane belongs to the project. Its list is fetched
// when the page loads, when the pane comes into view, and every interval
// of the settings (10 seconds unless they say otherwise).
func TestLintPaneStandsInTheDock(t *testing.T) {
	srv, _ := testServer(t)
	body := get(t, srv, "/").Body.String()
	for _, want := range []string{`id="lint-pane" data-pane="lint"`, `hx-get="/lint"`, `every 10s`} {
		if !strings.Contains(body, want) {
			t.Errorf("page does not carry %s", want)
		}
	}
	off := 0
	srv.cfg.Lint.Interval = &off
	if body := get(t, srv, "/").Body.String(); strings.Contains(body, "every 0s") || !strings.Contains(body, `hx-get="/lint"`) {
		t.Error("an interval of 0 still polls, or drops the pane")
	}
}

// Issue #252: /lint lists the findings of the whole project, each opening
// its page at its line, and says how many there are, for the tab's mark.
func TestLintListsFindings(t *testing.T) {
	srv, root := testServer(t)
	body := get(t, srv, "/lint").Body.String()
	for _, want := range []string{`data-findings="1"`, `data-path="chapter2/broken.qmd"`, `data-line="5"`, "unclosed Quarto block fence"} {
		if !strings.Contains(body, want) {
			t.Errorf("/lint does not carry %s:\n%s", want, body)
		}
	}
	if err := os.WriteFile(filepath.Join(root, "chapter2", "broken.qmd"), []byte("---\ntitle: Broken\norder: 3\n---\nfixed\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if body := get(t, srv, "/lint").Body.String(); !strings.Contains(body, `data-findings="0"`) || !strings.Contains(body, "No findings") {
		t.Errorf("/lint of a clean project:\n%s", body)
	}
}

// An interval the settings leave out is the default; one they give, 0
// included, is kept.
func TestLintIntervalSetting(t *testing.T) {
	path := filepath.Join(t.TempDir(), configFileName)
	if err := saveConfigFile(path, defaultConfig()); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(path)
	schema := string(b[:strings.Index(string(b), "config: #Config &")])
	for in, want := range map[string]int{"{}": 10, "{lint: interval: 0}": 0, "{lint: interval: 30}": 30} {
		if err := os.WriteFile(path, []byte(schema+"config: #Config & "+in+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		cfg, err := loadConfigFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if got := cfg.Lint.every(); got != want {
			t.Errorf("%s: interval = %d, want %d", in, got, want)
		}
	}
}

// The pane's script marks the Lint tab while there are findings, and a
// click on one opens its page at its line.
func TestLintPaneScript(t *testing.T) {
	for file, wants := range map[string][]string{
		"assets/static/dock.js":   {"lint: { label: 'Lint'"},
		"assets/static/app.js":    {"flagPane('lint',", "openPageAt("},
		"assets/static/editor.js": {"function focusLine("},
		"assets/static/app.css":   {".lint-list"},
		"help/en/panes.md":        {"Lint"},
		"help/de/panes.md":        {"Lint"},
	} {
		src, err := assets.ReadFile(file)
		if err != nil {
			src, err = helpFS.ReadFile(file)
		}
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range wants {
			if !assetContains(file, string(src), want) {
				t.Errorf("%s does not carry %q", file, want)
			}
		}
	}
}
