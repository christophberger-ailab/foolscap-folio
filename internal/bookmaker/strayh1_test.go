package bookmaker

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// Issue #250: a page has one h1, its first heading; content divs may
// repeat it, since a render keeps one of them.
func TestStrayH1s(t *testing.T) {
	for _, tt := range []struct {
		name, src string
		want      []int
	}{
		{"none", "Text\n\n## Sub\n", nil},
		{"one", "# Title\n\nText\n\n## Sub\n", nil},
		{"second h1", "# Title\n\n## Sub\n\n# Again\n", []int{5}},
		{"after h2", "## Sub\n\n# Late\n", []int{3}},
		{"front matter counts", "---\ntitle: T\n# yaml comment\n---\n# Title\n\n# Two\n", []int{7}},
		{"in code", "# Title\n\n```\n# shell comment\n```\n", nil},
		{"repeated in content divs", "::: explanation\n# Title\n\n## Sub\n:::\n\n::: tutorial\n# Title\n:::\n", nil},
		{"different in content divs", "::: explanation\n# Title\n:::\n\n::: tutorial\n# Other\n:::\n", []int{6}},
		{"twice in one div", "::: explanation\n# Title\n\n# Title\n:::\n", []int{4}},
		{"outside after a div", "::: explanation\n# Title\n:::\n\n# Title\n", []int{5}},
		{"in a callout", "# Title\n\n::: {.callout-note}\n# Note\n:::\n", nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := StrayH1s(tt.src); !slices.Equal(got, tt.want) {
				t.Errorf("StrayH1s(%q) = %v, want %v", tt.src, got, tt.want)
			}
		})
	}
}

// A render warns about a stray h1, and a draft marks it where it stands.
func TestStrayH1Render(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "book", "index.md"), "---\ntitle: Book\n---\nIntro\n")
	writeFile(t, filepath.Join(dir, "book", "a.md"), "---\norder: 1\n---\n# Alpha\n\nText\n\n# Stray\n\nMore\n")
	tree, err := LoadTree(filepath.Join(dir, "book"), dir, quarto)
	if err != nil {
		t.Fatal(err)
	}
	const mark = "::: {.callout-warning .folio-review title=\"\"}\n**Stray h1:** a page has one h1, its first heading. Make this one h2 or lower.\n:::\n\n#"
	for _, draft := range []bool{false, true} {
		res, err := Flatten(tree, Options{ProjectRoot: dir, Draft: draft})
		if err != nil {
			t.Fatal(err)
		}
		if !slices.ContainsFunc(res.Warnings, func(w string) bool { return strings.Contains(w, `a.md: stray h1 heading "Stray"`) }) {
			t.Errorf("draft %v: no warning in %q", draft, res.Warnings)
		}
		if got := strings.Contains(res.Content, mark); got != draft {
			t.Errorf("draft %v: marked %v:\n%s", draft, got, res.Content)
		}
		page, warns := PageMarkdown(tree.Children[0], "", Options{ProjectRoot: dir, Draft: draft})
		if len(warns) != 1 || strings.Contains(page, mark) != draft {
			t.Errorf("draft %v: website page %q, warnings %q", draft, page, warns)
		}
	}
}
