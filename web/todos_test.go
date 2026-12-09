package web

import (
	"html"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/christophberger-ailab/foolscap-folio/internal/markdown"
)

// Issue #245: the settings file lists what marks a todo, folio's own
// marks to begin with, and the user may write their own.
func TestTodoMarksAreSettings(t *testing.T) {
	path := filepath.Join(t.TempDir(), configFileName)
	if err := saveConfigFile(path, defaultConfig()); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(path)
	for _, want := range []string{"todos: [...string]", `todos: ["==TODO==", "TODO", "TBD", "???"]`} {
		if !strings.Contains(string(b), want) {
			t.Errorf("the settings file is missing %q:\n%s", want, b)
		}
	}
	got, err := todoMarksIn(path)
	if err != nil || !slices.Equal(got, markdown.DefaultTodoMarks) {
		t.Errorf("todoMarksIn = %v, %v; want %v", got, err, markdown.DefaultTodoMarks)
	}

	text := string(b)
	schema := text[:strings.Index(text, "config: #Config &")]
	if err := os.WriteFile(path, []byte(schema+`config: #Config & {todos: ["FIXME"]}`+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got, err := todoMarksIn(path); err != nil || !slices.Equal(got, []string{"FIXME"}) {
		t.Errorf("todoMarksIn = %v, %v; want [FIXME]", got, err)
	}
	if got, err := todoMarksIn(filepath.Join(t.TempDir(), "none.cue")); err != nil || got != nil {
		t.Errorf("no file: got %v, %v; want nil, nil", got, err)
	}
}

// The editor and the preview find the user's marks: the page carries
// their pattern; a render from the panel gets the marks.
func TestThePageCarriesTheTodoPattern(t *testing.T) {
	srv, _ := testServer(t)
	srv.mu.Lock()
	srv.cfg.Todos = []string{"FIXME", "??"}
	srv.mu.Unlock()

	body := html.UnescapeString(get(t, srv, "/content?path=chapter2/second.qmd").Body.String())
	if want := `data-todo-pattern="\bFIXME\b|\?\?"`; !strings.Contains(body, want) {
		t.Errorf("the page does not carry %q:\n%s", want, body)
	}

	srv.mu.Lock()
	sels, err := srv.selections(projectPrefs{Topics: []string{"chapter2"}, Formats: []string{"pdf"}})
	srv.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	if len(sels) == 0 || !slices.Equal(sels[0].Config.TodoMarks, []string{"FIXME", "??"}) {
		t.Errorf("the render does not get the user's todo marks: %+v", sels)
	}
}

// The editor paints every mark the pattern finds, and only whole ones.
func TestEditorTodoOverlay(t *testing.T) {
	script := jsFunc(t, "assets/static/editor.js", "todoOverlay") + `
const o = todoOverlay(new RegExp(String.raw` + "`" + markdown.TodoPattern(nil) + "`" + `));
const line = "a TODO, TODOs, ==TODO== and ??? TBD.";
const stream = {string: line, pos: 0};
const out = [];
while (stream.pos < line.length) {
  const from = stream.pos;
  if (o.token(stream)) out.push(line.slice(from, stream.pos));
}
console.log(out.join("|"));
`
	if got, want := runNode(t, script), "TODO|==TODO==|???|TBD\n"; got != want {
		t.Errorf("todoOverlay marks %q, want %q", got, want)
	}
}

// The comments pane lists the comments holding any mark, without it.
func TestFindCommentTodosOfTheUsersMarks(t *testing.T) {
	script := `var codeFence = /^ {0,3}(` + "`" + `{3,}|~{3,})(.*)$/;
function parseCommentMarker(d) { return null; }
` + jsFunc(t, "assets/static/preview.js", "splitFrontmatter") +
		jsFunc(t, "assets/static/preview.js", "maskCode") +
		jsFunc(t, "assets/static/preview.js", "findCommentTodos") + `
const page = "<!-- TBD: who -->\n<!-- TODOs are fine -->\n<!-- ask ??? -->\n";
for (const todo of findCommentTodos(page, new RegExp(String.raw` + "`" + markdown.TodoPattern(nil) + "`" + `))) {
  console.log(JSON.stringify([page.slice(todo.at, todo.at + 3), todo.text]));
}
console.log(findCommentTodos(page, null).length);`
	want := `["TBD","who"]
["???","ask"]
0
`
	if got := runNode(t, script); got != want {
		t.Errorf("findCommentTodos:\n%s\nwant:\n%s", got, want)
	}
}
