package web

import (
	"net/url"
	"strings"
	"testing"
)

// UI.14-12: the Scratchpad pane stands in the dock with or without a
// project, and says that what is pasted into it lives in the browser only.
func TestScratchpadPane(t *testing.T) {
	srv, _ := testServer(t)
	post(t, srv, "/open", url.Values{"path": {fixture(t)}})
	for name, body := range map[string]string{
		"project":    get(t, srv, "/").Body.String(),
		"no project": get(t, bareServer(t), "/").Body.String(),
	} {
		for _, want := range []string{
			`id="scratchpad-pane" data-pane="scratchpad"`,
			`id="scratchpad-list"`,
			`only as long as the app is open in the browser`,
			`<script src="/static/scratchpad.js" defer></script>`,
		} {
			if !strings.Contains(body, want) {
				t.Errorf("%s: page does not carry %s", name, want)
			}
		}
	}
}

// UI.14-12: pasting adds an entry at the bottom, each entry is editable and
// removable, and the entries are kept in sessionStorage, which outlives a
// switch to the Config page and back but not the tab.
func TestScratchpadScript(t *testing.T) {
	for file, wants := range map[string][]string{
		"assets/static/scratchpad.js": {"sessionStorage.setItem(SCRATCHPAD_KEY", "sessionStorage.getItem(SCRATCHPAD_KEY",
			"addEventListener('paste'", "function addScratch(", "function removeScratch(", "function renderScratchpad(", "'scratch-remove'"},
		"assets/static/dock.js": {"scratchpad: { label: 'Scratchpad', id: 'scratchpad-pane', scroll: '#scratchpad-list'"},
		"assets/static/app.css": {".scratch-entry", ".scratch-remove"},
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
