package web

import (
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"testing"
)

func postAnchors(t *testing.T, srv http.Handler, path, text string) []anchor {
	t.Helper()
	rec := post(t, srv, "/anchors", url.Values{"path": {path}, "text": {text}})
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	var v struct {
		Anchors []anchor `json:"anchors"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		t.Fatalf("%v: %s", err, rec.Body)
	}
	return v.Anchors
}

// UI.3-6-5-5, issue #186: a cross-reference's key completes from the
// headings and figures of the editor's text, then from those of the
// project's other pages; a heading's own identifier wins over its text,
// and a key two pages share is qualified with the page, as is one the
// edited page has too.
func TestAnchorsListsTargets(t *testing.T) {
	srv, root := testServer(t)
	files := map[string]string{
		"chapter2/third.qmd": "---\ntitle: Third\norder: 2\n---\n# Third\n\n## Einführung\n\n![Overview](o.png){#fig-overview}\n",
		"chapter2/loose.qmd": "# Loose\n\n## Einführung\n",
	}
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(root, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	text := "# Das Kontext-Menü {#contextmenue}\n\n## Unsaved\n\n## Third\n"
	got := postAnchors(t, srv, "chapter2/second.qmd", text)
	if len(got) < 2 || got[0] != (anchor{Ref: "contextmenue", Name: "Das Kontext-Menü"}) || got[1] != (anchor{Ref: "unsaved", Name: "Unsaved"}) {
		t.Fatalf("page's own anchors first: %+v", got)
	}
	want := map[anchor]bool{
		{Ref: "chapter2/third:third", Name: "Third", Path: "chapter2/third.qmd"}:           false,
		{Ref: "fig-overview", Name: "Overview", Path: "chapter2/third.qmd"}:                false,
		{Ref: "chapter2/third:einführung", Name: "Einführung", Path: "chapter2/third.qmd"}: false,
	}
	for _, a := range got {
		if _, ok := want[a]; ok {
			want[a] = true
		}
		if a.Path == "chapter2/second.qmd" {
			t.Errorf("the saved page shows up besides the editor's text: %+v", a)
		}
	}
	for a, seen := range want {
		if !seen {
			t.Errorf("missing %+v in %+v", a, got)
		}
	}
}

func TestAnchorsRefusesAPathOutsideTheProject(t *testing.T) {
	srv, _ := testServer(t)
	if rec := post(t, srv, "/anchors", url.Values{"path": {"../x.md"}, "text": {"# A"}}); rec.Code != http.StatusBadRequest {
		t.Errorf("status %d", rec.Code)
	}
}

// UI.3-6-5-5: what follows the "#" matches anywhere in a key or a name,
// ignoring case; a key starting with it comes first.
func TestAnchorMatches(t *testing.T) {
	script := jsFunc(t, "assets/static/editor.js", "anchorMatches") + `
const as = [{ref: "einführung", name: "Einführung"}, {ref: "contextmenue", name: "Das Kontext-Menü"}, {ref: "das-ende", name: "Das Ende"}];
for (const q of ["", "das-k", "DAS", "menü", "nope"]) {
  console.log(JSON.stringify(q) + ":" + anchorMatches(as, q).map(a => a.ref).join(","));
}`
	want := `"":einführung,contextmenue,das-ende
"das-k":contextmenue
"DAS":das-ende,contextmenue
"menü":contextmenue
"nope":
`
	if got := runNode(t, script); got != want {
		t.Errorf("anchorMatches:\n%s\nwant:\n%s", got, want)
	}
}

// UI.3-6-5-6, issue #194: the headings of slides and speaker notes, on the edited
// page or another, are not offered.
func TestAnchorsSkipSlides(t *testing.T) {
	srv, root := testServer(t)
	if err := os.WriteFile(filepath.Join(root, "chapter2/third.qmd"), []byte("# Third\n\n::: slide\n## Other slide\n:::\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, a := range postAnchors(t, srv, "chapter2/second.qmd", "# Second\n\n::: {.slide}\n## Own slide\n:::\n\n::: notes\n## Own note\n:::\n") {
		if a.Name == "Other slide" || a.Name == "Own slide" || a.Name == "Own note" {
			t.Errorf("offered %+v", a)
		}
	}
}
