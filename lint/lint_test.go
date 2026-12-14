package lint

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

// The whole-project topic `all` names no content folder, so linting
// it means linting every file — the same as passing no topic at all.
func TestRunWithWholeProjectTopicLintsEverything(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "calltaker"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(root, "calltaker", "index.qmd"), "::: a\nx\n:::\n")
	writeFile(t, filepath.Join(root, "index.qmd"), "::: b\ny\n:::\n")

	for _, topic := range []string{"", "all", "topic-all"} {
		if err := Run(root, topic, ""); err != nil {
			t.Errorf("Run(%q) = %v, want no findings", topic, err)
		}
	}
	if err := Run(root, "calltakr", ""); err == nil {
		t.Error("an unknown topic should still be reported as a missing folder")
	}
}

func TestCheckFences(t *testing.T) {
	cases := []struct {
		name     string
		body     string
		wantLine []int
	}{
		{
			name:     "matched simple",
			body:     "::: {.callout}\nhi\n:::\n",
			wantLine: nil,
		},
		{
			name:     "unmatched open",
			body:     "::: {.callout}\nhi\n",
			wantLine: []int{1},
		},
		{
			name:     "nested matched",
			body:     "::: outer\n::: inner\ntext\n:::\n:::\n",
			wantLine: nil,
		},
		{
			name:     "nested unmatched inner",
			body:     "::: outer\n::: inner\ntext\n:::\n",
			wantLine: []int{1},
		},
		{
			name:     "four-colon fences",
			body:     ":::: {.panel-tabset}\n::: a\nx\n:::\n::::\n",
			wantLine: nil,
		},
		{
			name:     "fences in HTML comments are skipped",
			body:     "<!-- ::: {.x} -->\n<!--\n::: {.y}\n-->\n::: {.z}\n",
			wantLine: []int{5},
		},
		{
			name:     "bare ::: is a closer, not an opener",
			body:     ":::\n",
			wantLine: nil,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			p := filepath.Join(dir, "f.qmd")
			writeFile(t, p, tc.body)
			findings, err := CheckFences(p)
			if err != nil {
				t.Fatalf("CheckFences: %v", err)
			}
			if len(findings) != len(tc.wantLine) {
				t.Fatalf("got %d findings, want %d: %+v", len(findings), len(tc.wantLine), findings)
			}
			for i, f := range findings {
				if f.Line != tc.wantLine[i] {
					t.Errorf("finding %d: line %d, want %d", i, f.Line, tc.wantLine[i])
				}
			}
		})
	}
}

// Plain .md pages are linted like .qmd pages.
func TestRunLintsMarkdownPages(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "index.md"), "::: open\nnever closed\n")
	if err := Run(root, "", ""); err == nil {
		t.Error("an unbalanced fence in index.md went unreported")
	}
}

// A reference to nothing is a finding.
func TestRunReportsUnknownReferences(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "book"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(root, "folio.yml"), "topics:\n  book: {}\n")
	writeFile(t, filepath.Join(root, "book", "index.md"), "# Book\n\n## Here\n\n[](#here)\n")
	if err := Run(root, "", ""); err != nil {
		t.Errorf("a good reference was reported: %v", err)
	}
	writeFile(t, filepath.Join(root, "book", "index.md"), "# Book\n\n[](#nowhere)\n")
	if got := referenceFindings(root, []string{"book/index.md"}); len(got) != 1 || !strings.HasPrefix(got[0].String(), "book/index.md:3: references: ") {
		t.Errorf("findings = %q", got)
	}
}

// Issue #250: an h1 that is not the page's first heading is a finding.
func TestCheckH1s(t *testing.T) {
	root := t.TempDir()
	p := filepath.Join(root, "index.md")
	writeFile(t, p, "---\ntitle: T\n---\n# Title\n\n## Sub\n\n# Stray\n")
	findings, err := CheckH1s(p)
	if err != nil {
		t.Fatal(err)
	}
	if len(findings) != 1 || findings[0].Line != 8 || !strings.Contains(findings[0].Message, "h1") {
		t.Errorf("findings = %+v", findings)
	}
	if err := Run(root, "", ""); err == nil {
		t.Error("a stray h1 went unreported")
	}
}

// Issue #252: a figure whose identifier a heading of its page has already
// is a finding, at the figure's line; Check lists the findings for folio
// web.
func TestCheckReportsClashes(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "book"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(root, "folio.yml"), "topics:\n  book: {}\n")
	writeFile(t, filepath.Join(root, "book", "index.md"), "# Book\n\n## Setup\n\n![Setup](a.png){#setup}\n\n# Stray\n")
	r, err := Check(root, "", "")
	if err != nil {
		t.Fatal(err)
	}
	if r.Files != 1 {
		t.Errorf("Files = %d, want 1", r.Files)
	}
	var got []string
	for _, f := range r.Findings {
		got = append(got, f.String())
	}
	want := []string{"book/index.md:7: stray h1", `book/index.md:5: references: figure "Setup"`}
	if len(got) != len(want) {
		t.Fatalf("findings = %q", got)
	}
	for i, w := range want {
		if !strings.HasPrefix(got[i], w) {
			t.Errorf("finding %d = %q, want %q…", i, got[i], w)
		}
	}
}

// Issue #254: the linter leaves out what folio writes: the output
// directory and every format's own dir, also inside a topic's folder.
func TestCheckSkipsOutputDirs(t *testing.T) {
	root := t.TempDir()
	bad := "::: open\nnever closed\n"
	for _, d := range []string{"book", "_output/web", "out/web", "site", "book/print"} {
		if err := os.MkdirAll(filepath.Join(root, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	writeFile(t, filepath.Join(root, "book", "index.md"), "# Book\n")
	for _, d := range []string{"_output/web", "out/web", "site", "book/print"} {
		writeFile(t, filepath.Join(root, d, "index.md"), bad)
	}
	writeFile(t, filepath.Join(root, "folio.yml"), "output: out\ntopics:\n  book: {}\n"+
		"formats:\n  web: {}\n  site: {type: html, dir: site}\n  print: {type: docx, dir: \"{topic}/print\"}\n")
	for _, topic := range []string{"", "book"} {
		r, err := Check(root, topic, "")
		if err != nil {
			t.Fatal(err)
		}
		// _output is not this project's output: it is linted.
		want := 0
		if topic == "" {
			want = 1
		}
		if len(r.Findings) != want {
			t.Errorf("Check(%q) findings = %v, want %d", topic, r.Findings, want)
		}
	}

	// Without a folio.yml, the default output directory is left out.
	os.Remove(filepath.Join(root, "folio.yml"))
	if r, err := Check(root, "", ""); err != nil || len(r.Findings) != 3 || r.Findings[0].File == "_output/web/index.md" {
		t.Errorf("without folio.yml: %v, %v", r.Findings, err)
	}
}
