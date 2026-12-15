package web

import (
	"strings"
	"testing"
)

// UI.7-2-2: a block pasted onto a line holding nothing but the editor's
// auto-indent keeps its own indentation, so YAML typed elsewhere reads the
// same in folio.yml (issue #277).
func TestKeepPastedIndent(t *testing.T) {
	script := jsFunc(t, "assets/static/config.js", "keepPastedIndent") + `
const lines = ["title: x", "  port: 8198", "  ", "  a: b"];
const cm = {getLine: n => lines[n]};
function paste(origin, line, ch, text) {
  const change = {origin, from: {line, ch}, to: {line, ch}, text,
    update(from, to, text) { this.from = from; }};
  keepPastedIndent(cm, change);
  console.log(change.from.line + ":" + change.from.ch);
}
paste("paste", 2, 2, ["bundles:", "  superguide:"]);
paste("paste", 2, 1, ["bundles:", "  superguide:"]);
paste("paste", 2, 2, ["bundles: {}"]);
paste("paste", 3, 4, ["c", "d: e"]);
paste("+input", 2, 2, ["", ""]);`
	want := "2:0\n2:0\n2:2\n3:4\n2:2"
	if got := strings.TrimSpace(runNode(t, script)); got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

// UI.7-2-2: Tab indents with spaces, since YAML takes no tabs: a selection
// is indented, else spaces are inserted.
func TestYAMLTab(t *testing.T) {
	script := jsFunc(t, "assets/static/config.js", "yamlTab") + `
for (const sel of [false, true]) {
  yamlTab({somethingSelected: () => sel, execCommand: c => console.log(c)});
}`
	if got := strings.TrimSpace(runNode(t, script)); got != "insertSoftTab\nindentMore" {
		t.Errorf("got %q", got)
	}
}
