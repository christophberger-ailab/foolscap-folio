package web

import (
	"html"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// The preview shows {{name}} and {{< var name >}} resolved: the page
// carries the variables of its topic, _variables.yml's winning over
// folio.yml's, for preview.js to put in (issue #124).
func TestThePreviewGetsTheVariablesOfThePagesTopic(t *testing.T) {
	srv, root := testServer(t)
	writeConfig(t, root, "vars: {version: '1.0', owner: Me}\n"+strings.Replace(testConfig, "chapter2:\n", "chapter2: {vars: {area: Two}}\n", 1))
	if err := os.WriteFile(filepath.Join(root, "_variables.yml"), []byte("version: dev\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	body := html.UnescapeString(get(t, srv, "/content?path=chapter2/second.qmd").Body.String())
	for _, want := range []string{`data-variables=`, `"version":"dev"`, `"owner":"Me"`, `"area":"Two"`, `"topic":"chapter2"`, `"date":"`} {
		if !strings.Contains(body, want) {
			t.Errorf("the page does not carry %q:\n%s", want, body)
		}
	}
}

// preview.js puts the variables in before the Markdown is parsed, as the
// render does before it parses.
func TestPreviewResolvesVariables(t *testing.T) {
	for file, wants := range map[string][]string{
		"assets/static/preview.js": {"function resolveVariables(body, vars)", "resolveVariables(page.body, vars)"},
		"assets/static/app.js":     {"calloutTitles(), pageVariables());", "form.getAttribute('data-variables')"},
	} {
		src, err := assets.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range wants {
			if !assetContains(file, string(src), want) {
				t.Errorf("%s does not resolve variables, missing %q", file, want)
			}
		}
	}
}

// The preview leaves a variable without a value empty, as a render does
// (issue #287), and keeps code as written.
func TestPreviewEmptiesUndefinedVariables(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not installed")
	}
	src, err := os.ReadFile("assets/static/preview.js")
	if err != nil {
		t.Fatal(err)
	}
	var fns []string
	for _, re := range []string{`(?m)^var codeFence = .*$`, `(?m)^var varRef = .*$`, `(?m)^var nameRef = .*$`,
		`(?s)\nfunction resolveVariables\(.*?\n}\n`, `(?s)\nfunction outsideCode\(.*?\n}\n`} {
		m := regexp.MustCompile(re).Find(src)
		if m == nil {
			t.Fatalf("preview.js lacks %s", re)
		}
		fns = append(fns, string(m))
	}
	script := strings.Join(fns, "\n") + "\nprocess.stdout.write(resolveVariables(" +
		"\"a {{v}} b {{nope}} c {{< var nope >}} `{{nope}}`\\n```\\n{{nope}}\\n```\", {v: \"V\"}));"
	out, err := exec.Command(node, "-e", script).CombinedOutput()
	if err != nil {
		t.Fatalf("node: %v\n%s", err, out)
	}
	if want := "a V b  c  `{{nope}}`\n```\n{{nope}}\n```"; string(out) != want {
		t.Errorf("got %q, want %q", out, want)
	}
}
