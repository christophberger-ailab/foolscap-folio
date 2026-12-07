package web

import (
	"encoding/json"
	"strings"
	"testing"
)

// tableScript loads table.js into node and runs body with src, the
// argument, at hand.
func tableScript(body string) string {
	return `
const fs = require("fs");
const vm = require("vm");
const ctx = vm.createContext({console});
vm.runInContext(fs.readFileSync("assets/static/table.js", "utf8"), ctx);
ctx.src = process.argv[1];
vm.runInContext(` + jsonString(body) + `, ctx);
`
}

// UI.3-4-13: a table's source is read and written back with its columns
// lined up, its alignment and escaped pipes kept (issue #230).
func TestTableFormat(t *testing.T) {
	script := tableScript(`
var lines = src.split("\n");
var t = parseTable(lines.slice(0, tableEnd(lines, 0)));
console.log(t ? formatTable(t).join("\n") : "null");`)
	for _, c := range []struct{ name, src, want string }{
		{"aligned", "| a | bb |\n|:--|--:|\n| ccc | d |\n\nafter",
			"| a   | bb  |\n| :-- | --: |\n| ccc | d   |"},
		{"no outer pipes", "a|b\n-|:-:\n1|2", "| a   | b   |\n| --- | :-: |\n| 1   | 2   |"},
		{"escaped pipe", "| `x\\|y` | z |\n|---|---|", "| `x\\|y` | z   |\n| ------ | --- |"},
		{"short row", "| a | b |\n|---|---|\n| 1 |", "| a   | b   |\n| --- | --- |\n| 1   |     |"},
		{"long row kept", "| a |\n|---|\n| 1 | 2 |", "| a   |     |\n| --- | --- |\n| 1   | 2   |"},
		{"indent", "  | a |\n  |---|", "  | a   |\n  | --- |"},
		{"no table", "a | b\nc | d", "null"},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := strings.TrimRight(runNode(t, script, c.src), "\n"); got != c.want {
				t.Errorf("got\n%s\nwant\n%s", got, c.want)
			}
		})
	}
}

// UI.3-4-13: rows and columns are added, deleted and moved, and a cell is
// edited, on the table's source; what cannot be done changes nothing.
func TestTableEdit(t *testing.T) {
	const table = "| h1 | h2 |\n|:---|---:|\n| a | b |\n| c | d |"
	script := tableScript(`
var args = JSON.parse(src);
var t = parseTable(args.table.split("\n"));
var next = editTable(t, args.op, args.row, args.col, args.text);
console.log(next ? formatTable(next).join("|\n").replace(/ +/g, " ") : "null");`)
	for _, c := range []struct{ op, args, want string }{
		{"row-above", `"row": 2, "col": 0`, "| h1 | h2 ||\n| :-- | --: ||\n| a | b ||\n| | ||\n| c | d |"},
		{"row-below", `"row": 0, "col": 0`, "| h1 | h2 ||\n| :-- | --: ||\n| | ||\n| a | b ||\n| c | d |"},
		{"row-above", `"row": 0, "col": 0`, "null"},
		{"row-delete", `"row": 1, "col": 1`, "| h1 | h2 ||\n| :-- | --: ||\n| c | d |"},
		{"row-delete", `"row": 0, "col": 1`, "null"},
		{"row-up", `"row": 2, "col": 0`, "| h1 | h2 ||\n| :-- | --: ||\n| c | d ||\n| a | b |"},
		{"row-up", `"row": 1, "col": 0`, "null"},
		{"row-down", `"row": 1, "col": 0`, "| h1 | h2 ||\n| :-- | --: ||\n| c | d ||\n| a | b |"},
		{"row-down", `"row": 2, "col": 0`, "null"},
		{"col-left", `"row": 1, "col": 1`, "| h1 | | h2 ||\n| :-- | --- | --: ||\n| a | | b ||\n| c | | d |"},
		{"col-right", `"row": 0, "col": 1`, "| h1 | h2 | ||\n| :-- | --: | --- ||\n| a | b | ||\n| c | d | |"},
		{"col-delete", `"row": 2, "col": 0`, "| h2 ||\n| --: ||\n| b ||\n| d |"},
		{"col-move-left", `"row": 0, "col": 1`, "| h2 | h1 ||\n| --: | :-- ||\n| b | a ||\n| d | c |"},
		{"col-move-left", `"row": 0, "col": 0`, "null"},
		{"col-move-right", `"row": 0, "col": 0`, "| h2 | h1 ||\n| --: | :-- ||\n| b | a ||\n| d | c |"},
		{"col-move-right", `"row": 0, "col": 1`, "null"},
		{"cell", `"row": 2, "col": 1, "text": " x|y \\| z\nw "`, "| h1 | h2 ||\n| :-- | ----------: ||\n| a | b ||\n| c | x\\|y \\| z w |"},
		{"bogus", `"row": 0, "col": 0`, "null"},
	} {
		t.Run(c.op, func(t *testing.T) {
			args := `{"table": ` + jsonString(table) + `, "op": "` + c.op + `", ` + c.args + `}`
			if got := strings.TrimRight(runNode(t, script, args), "\n"); got != c.want {
				t.Errorf("%s %s: got\n%s\nwant\n%s", c.op, c.args, got, c.want)
			}
		})
	}
	single := tableScript(`
var t = parseTable(src.split("\n"));
console.log(editTable(t, "col-delete", 0, 0) === null);`)
	if got := strings.TrimSpace(runNode(t, single, "| a |\n|---|")); got != "true" {
		t.Errorf("deleting the only column: %s", got)
	}
}

// UI.3-4-13: the app loads the table editor, and the preview offers it.
func TestTableEditorWired(t *testing.T) {
	for file, wants := range map[string][]string{
		"assets/templates/app.html.tmpl": {`<script src="/static/table.js" defer></script>`},
		"assets/static/table.js":         {"addEventListener('contextmenu'", "addEventListener('dblclick'", "cm.replaceRange("},
		"assets/static/app.css":          {".table-menu"},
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

func jsonString(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}
