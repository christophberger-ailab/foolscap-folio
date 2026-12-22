package web

import "testing"

// A passage is commented in the editor, signed, replied to, removed, and
// highlighted in the preview (spec-web.yaml 3-8). Both happen in the browser; what a Go test can check
// is that the scripts and the stylesheet still carry the pieces that do it.
func TestCommentsInEditorAndPreview(t *testing.T) {
	for file, wants := range map[string][]string{
		"assets/static/editor.js":  {"function addComment(", "function focusComment(", "'Ctrl-Alt-M': addComment", "mountCommentRail();", "function replyToComment(", "'Ctrl-Alt-R': replyToComment", "getAttribute('data-user')", "function commentMeta(instance)", "function removeComment(", "window.confirm(", "comment-remove"},
		"assets/static/preview.js": {"function parseCommentMarker(", "function markComments(", "markComments(el);", "marked.lexer(unblockComments(src))", "'<<+': 'reply'", "function threadReply(", "function commentReply(", "function commentRemoval("},
		"assets/static/app.js":     {"focusComment(Number("},
		"assets/static/app.css":    {"--comment:", ".comment-rail", ".comment-add", ".folio-comment", ".comment-remove"},
	} {
		src, err := assets.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range wants {
			if !assetContains(file, string(src), want) {
				t.Errorf("%s does not handle comments, missing %q", file, want)
			}
		}
	}
}

// Comments are edited and replied to in the Comments pane (spec-web.yaml
// 14-8-2 to 14-8-5). As above, a Go test can only check that the pieces
// are there.
func TestCommentsEditableInPane(t *testing.T) {
	for file, wants := range map[string][]string{
		"assets/static/editor.js": {"function commentMarkerAt(", "function commentLine(", "function editComment(", "function writeReply(", "marker.text !== was"},
		"assets/static/app.js":    {"function startCommentEdit(", "function saveCommentEdit(", "author === commentUser()", "comments-edit", "editComment(", "writeReply(", "evt.key === 'Escape'"},
		"assets/static/app.css":   {".comments-form", ".comments-edit"},
		"help/en/panes.md":        {"`Edit`", "`Save`"},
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
				t.Errorf("%s does not edit comments in the pane, missing %q", file, want)
			}
		}
	}
}

// A comment added with the rail's "+" is written in the Comments pane: the
// pane comes to the front with the new comment in edit mode, its field
// having the focus (spec-web.yaml 14-8-6). Ctrl-Alt-M still leaves the
// cursor in the editor.
func TestPlusCommentsInPane(t *testing.T) {
	src, err := assets.ReadFile("assets/static/editor.js")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"addComment(cm, true)", "openPane('comments')", "startCommentEdit(index, -1)", "'Ctrl-Alt-M': addComment"} {
		if !assetContains("assets/static/editor.js", string(src), want) {
			t.Errorf("editor.js does not write a new comment in the pane, missing %q", want)
		}
	}
}

// UI.14-8-7: the Comments pane lists the TODOs written inside HTML
// comments -- not those in code, nor a comment marker's own text -- each
// with the comment's text around the TODO, which the pane renders as
// Markdown.
func TestFindCommentTodos(t *testing.T) {
	script := `var codeFence = /^ {0,3}(` + "`" + `{3,}|~{3,})(.*)$/;
function parseCommentMarker(d) { return /^\s*(<<\+|<<|>>)/.test(d) ? {} : null; }
` + jsFunc(t, "assets/static/preview.js", "splitFrontmatter") +
		jsFunc(t, "assets/static/preview.js", "maskCode") +
		jsFunc(t, "assets/static/preview.js", "findCommentTodos") + `
const page = "---\ntitle: <!-- ==TODO== front -->\n---\n# A\n<!-- ==TODO== See [docs](https://example.com). -->\n" +
  "<!-- a plain comment -->\n` + "`" + `<!-- ==TODO== code -->` + "`" + `\n` + "```" + `\n<!-- ==TODO== fenced -->\n` + "```" + `\n" +
  "<!-- << ==TODO== marker -->x<!-- >> -->\n<!--\nWhy ==TODO==\n  - item\n-->\n<!-- ==TODO== -->\n";
for (const todo of findCommentTodos(page, /==TODO==/)) {
  console.log(JSON.stringify([page.slice(todo.at, todo.at + 8), todo.text]));
}`
	want := `["==TODO==","See [docs](https://example.com)."]
["==TODO==","Why\n  - item"]
["==TODO==",""]
`
	if got := runNode(t, script); got != want {
		t.Errorf("findCommentTodos:\n%s\nwant:\n%s", got, want)
	}
}

// UI.14-8-7, 14-8-8: the pane shows the TODOs below the comments, their
// text as sanitized Markdown, links opening apart from the app; a click
// elsewhere on one puts the editor's cursor at it. The Comments tab
// carries a mark while the page has a comment or a TODO in a comment,
// whether the pane is in view or not.
func TestCommentTodosInPane(t *testing.T) {
	for file, wants := range map[string][]string{
		"assets/static/app.js":    {"findCommentTodos(text, todoMarks())", "function todoEntry(", "marked.parse(", "sanitize(", "focusTodo(", "flagPane('comments',", "function flagComments("},
		"assets/static/editor.js": {"function focusTodo("},
		"assets/static/dock.js":   {"function flagPane(", "paneFlags[name]"},
		"assets/static/app.css":   {".comments-todo", ".dock-tab.flagged"},
		"help/en/panes.md":        {"TODO"},
		"help/de/panes.md":        {"TODO"},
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
				t.Errorf("%s does not show TODOs in the Comments pane, missing %q", file, want)
			}
		}
	}
}

// The preview's unblockComments, like the render's, ends a comment at its
// first "-->": a marker alone on its line is not joined to a later
// comment that has text after it (issue #289).
func TestUnblockCommentsStopsAtTheCommentsEnd(t *testing.T) {
	script := `var codeFence = /^ {0,3}(` + "`" + `{3,}|~{3,})(.*)$/;
function parseCommentMarker(d) { return /^\s*(<<\+|<<|>>)/.test(d) ? {} : null; }
` + jsFunc(t, "assets/static/preview.js", "maskCode") +
		jsFunc(t, "assets/static/preview.js", "unblockComments") + `
console.log(JSON.stringify(unblockComments("<!-- << a -->\n<!-- x --> text\n<!-- << b --> c\n")));`
	want := `"<!-- << a -->\n<!-- x --> text\n` + "\u200b" + `<!-- << b --> c\n"` + "\n"
	if got := runNode(t, script); got != want {
		t.Errorf("unblockComments: %s, want %s", got, want)
	}
}
