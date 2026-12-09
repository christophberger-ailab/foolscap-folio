package project

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBalancedFences(t *testing.T) {
	tests := []struct {
		name string
		src  string
		want bool
	}{
		{"no fences", "# Heading\n\nBody text.\n", true},
		{"paired", "::: {.callout-note}\nNote text.\n:::\n", true},
		{"paired more colons", ":::: columns\ntext\n::::\n", true},
		{"nested", ":::: columns\n::: {.column}\ntext\n:::\n::::\n", true},
		{"unclosed", "::: {.callout-note}\nNote text.\n", false},
		{"close without open", "text\n:::\n", false},
		{"unclosed nested", ":::: columns\n::: {.column}\ntext\n::::\n", false},
		{"close with trailing spaces", "::: {.x}\ntext\n:::  \n", true},
		{"indented pair", "  ::: {.x}\n  text\n  :::\n", true},
		{"fence in code block ignored", "```\n::: not a fence\n```\n", true},
		{"colons in frontmatter ignored", "---\ntitle: \":::\"\n---\nbody\n", true},
		{"two colons are not a fence", "::x\ntext\n", true},
		{"fence in one-line comment ignored", "<!-- ::: {.x} -->\ntext\n", true},
		{"fences in multi-line comment ignored", "<!--\n::: {.x}\ntext\n-->\n", true},
		{"close in comment ignored", "::: {.x}\n<!--\n:::\n-->\n", false},
		{"fence after a comment counts", "<!-- note -->\n::: {.x}\n", false},
		{"fence after a comment's end counts", "<!-- note\n--> \n::: {.x}\ntext\n:::\n", true},
		{"comment in code block is code", "```\n<!--\n```\n::: {.x}\n", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := BalancedFences([]byte(tt.src)); got != tt.want {
				t.Errorf("BalancedFences(%q) = %v, want %v", tt.src, got, tt.want)
			}
		})
	}
}

func TestLoadMarksProblems(t *testing.T) {
	root := t.TempDir()
	files := map[string]string{
		"good.qmd":  "::: {.callout-note}\ntext\n:::\n",
		"bad.qmd":   "::: {.callout-note}\ntext\n",
		"stray.qmd": "# One\n\n# Two\n",
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(root, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	tree, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{
		"good.qmd":  "",
		"bad.qmd":   "Unclosed Quarto block fence",
		"stray.qmd": "Stray h1 heading in line 3",
	} {
		if got := tree.Find(name).Problem; !strings.HasPrefix(got, want) || want == "" && got != "" {
			t.Errorf("%s: Problem = %q, want %q…", name, got, want)
		}
	}
}
