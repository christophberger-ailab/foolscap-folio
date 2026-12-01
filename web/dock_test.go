package web

import (
	"net/url"
	"strings"
	"testing"
)

// UI.14: the panes beside the editor stand in a dock of tabbed groups. The
// page carries the dock and every pane, each named by data-pane, and none
// of the buttons, popups, or pane heads the dock replaces.
func TestPanesStandInTheDock(t *testing.T) {
	srv, _ := testServer(t)
	post(t, srv, "/open", url.Values{"path": {fixture(t)}})
	body := get(t, srv, "/").Body.String()
	for _, want := range []string{
		`id="dock"`,
		`id="dock-divider"`,
		`id="pane-menu-button"`,
		`id="comments-pane" data-pane="comments"`,
		`id="help-pane" data-pane="help"`,
		`id="render-pane" data-pane="render"`,
		`id="git-pane" data-pane="git"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("page does not carry %s", want)
		}
	}
	for _, unwanted := range []string{`<details class="render"`, `<details class="git"`, `class="pane-toggle"`, `class="side-pane-head"`, `id="render-panel"`, `id="git-panel"`} {
		if strings.Contains(body, unwanted) {
			t.Errorf("page still carries %s", unwanted)
		}
	}
	// The dock stands beside the editor, not inside what a page switch
	// replaces: the Git and Render panes outlive the page.
	content := strings.Index(body, `<div id="content">`)
	dock := strings.Index(body, `id="dock"`)
	if content < 0 || dock < 0 {
		t.Fatalf("content at %d, dock at %d", content, dock)
	}
	if git := strings.Index(body, `id="git-pane"`); git < content {
		t.Error("the Git pane is not placed after the editor")
	}
}

// UI.14-1: the panes of a page -- the preview and the copyedit tool -- come
// with the page, the others with the project.
func TestPagePanesComeWithThePage(t *testing.T) {
	srv, _ := testServer(t)
	body := get(t, srv, "/content?path=chapter2/second.qmd").Body.String()
	for _, want := range []string{`id="preview-pane" data-pane="preview"`, `id="copyedit" data-pane="copyedit"`} {
		if !strings.Contains(body, want) {
			t.Errorf("page switch does not bring %s", want)
		}
	}
	for _, unwanted := range []string{`id="git-pane"`, `id="render-pane"`, `id="help-pane"`, `id="comments-pane"`} {
		if strings.Contains(body, unwanted) {
			t.Errorf("page switch replaces %s, which belongs to the project", unwanted)
		}
	}
}

// UI.14-2: the Render and Git panes belong to the project, so opening one
// brings them in the #main swap; the top bar no longer holds them.
func TestOpenBringsTheProjectPanes(t *testing.T) {
	srv, _ := testServer(t)
	body := post(t, srv, "/open", url.Values{"path": {fixture(t)}}).Body.String()
	for _, want := range []string{`id="render-pane" data-pane="render"`, `id="git-pane" data-pane="git"`, `id="dock"`} {
		if !strings.Contains(body, want) {
			t.Errorf("open does not bring %s", want)
		}
	}
	for _, unwanted := range []string{`innerHTML:#render-panel`, `innerHTML:#git-panel`} {
		if strings.Contains(body, unwanted) {
			t.Errorf("open still swaps %s out of band", unwanted)
		}
	}
}

// UI.14-3: without a project there is no Git or Render pane to offer, but
// the help and the dock are there.
func TestDockWithoutAProject(t *testing.T) {
	srv := bareServer(t)
	body := get(t, srv, "/").Body.String()
	for _, want := range []string{`id="dock"`, `id="help-pane" data-pane="help"`} {
		if !strings.Contains(body, want) {
			t.Errorf("page without a project does not carry %s", want)
		}
	}
	for _, unwanted := range []string{`id="git-pane"`, `id="render-pane"`} {
		if strings.Contains(body, unwanted) {
			t.Errorf("page without a project carries %s", unwanted)
		}
	}
}

// UI.14: what moves tabs, splits groups, and remembers the layout runs in
// the browser; the Go test checks that the scripts and the stylesheet carry
// it.
func TestDockScripts(t *testing.T) {
	for file, wants := range map[string][]string{
		"assets/static/dock.js": {"function renderDock(", "function moveTab(", "function splitGroup(", "function closePane(", "function openPane(",
			"localStorage.setItem(DOCK_KEY", "'folio-shown'", "function dropZone(", "function migrateLayout("},
		"assets/static/app.js":           {"function updateComments(", "focusComment(", "startCommentEdit(", "removeComment("},
		"assets/static/app.css":          {".dock-group", ".dock-tab", ".dock-tab.active", ".dock-split", ".dock-sash", ".dock-drop", ".comments-entry", ".pane-menu"},
		"assets/templates/app.html.tmpl": {`<script src="/static/dock.js" defer></script>`},
	} {
		src, err := assets.ReadFile(file)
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

// UI.14-9: a toggle beside the Panes menu hides and shows the whole panes
// area; both sit at the top bar's right end, just left of Config, above
// the panes they act on.
func TestPanesToggle(t *testing.T) {
	srv, _ := testServer(t)
	post(t, srv, "/open", url.Values{"path": {fixture(t)}})
	body := get(t, srv, "/").Body.String()
	editor := strings.Index(body, `id="editor-panel"`)
	toggle := strings.Index(body, `id="panes-toggle"`)
	menu := strings.Index(body, `id="pane-menu-button"`)
	config := strings.Index(body, `class="button topbar-config"`)
	if editor < 0 || toggle < 0 || menu < 0 || config < 0 {
		t.Fatalf("editor at %d, toggle at %d, menu at %d, config at %d", editor, toggle, menu, config)
	}
	if !(editor < toggle && toggle < menu && menu < config) {
		t.Errorf("want Editor, then the toggle and the Panes menu, then Config; got editor %d, toggle %d, menu %d, config %d", editor, toggle, menu, config)
	}
	if !strings.Contains(body, `id="panes-toggle" aria-controls="dock" aria-expanded="true"`) {
		t.Error("the toggle does not say what it controls and whether it is expanded")
	}
	src, err := assets.ReadFile("assets/static/dock.js")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"function togglePanes(", "localStorage.setItem(DOCK_HIDDEN_KEY", "'#panes-toggle'"} {
		if !assetContains("assets/static/dock.js", string(src), want) {
			t.Errorf("dock.js does not carry %q", want)
		}
	}
}

// UI.14-5: a tab carries no close button, so a click near its name never
// closes the pane by accident; the Panes menu closes and opens panes.
func TestDockTabsHaveNoCloseButton(t *testing.T) {
	for _, file := range []string{"assets/static/dock.js", "assets/static/app.css"} {
		src, err := assets.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(src), "dock-tab-close") {
			t.Errorf("%s still carries the tab close button", file)
		}
	}
}

// UI.14-14: a group's tabs give up width down to a minimum and then wrap
// onto further rows rather than shrinking further or scrolling; dropping a
// dragged tab finds its place within the row under the pointer.
func TestDockTabsWrap(t *testing.T) {
	for file, wants := range map[string][]string{
		"assets/static/app.css": {
			".dock-tabs { flex: none; display: flex; flex-wrap: wrap;",
			".dock-tab { flex: 1 1 6rem; max-width: max-content;",
			".dock-tab.drop-after",
		},
		"assets/static/dock.js": {"evt.clientY < t.top", "classList.add('drop-after')"},
	} {
		src, err := assets.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range wants {
			if !assetContains(file, string(src), want) {
				t.Errorf("%s does not carry %q", file, want)
			}
		}
	}
	css, _ := assets.ReadFile("assets/static/app.css")
	if bar := normalizeCSS(string(css)); strings.Contains(bar, ".dock-tabs{flex:none;display:flex;overflow-x:auto") {
		t.Error("the tab bar still scrolls instead of wrapping")
	}
}
