package web

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// treeNumbers maps each page of the rendered tree to the number its row
// shows.
func treeNumbers(t *testing.T, body string) map[string]string {
	t.Helper()
	re := regexp.MustCompile(`(?s)<li class="page[^"]*" data-path="([^"]*)".*?<span class="num"[^>]*>([^<]*)</span>`)
	got := map[string]string{}
	for _, m := range re.FindAllStringSubmatch(body, -1) {
		got[m[1]] = m[2]
	}
	return got
}

// numberedFixture adds a fourth section to the fixture, with a chapter
// below it and a page below that chapter.
func numberedFixture(t *testing.T, root string) {
	t.Helper()
	for name, content := range map[string]string{
		"chapter2/fourth/index.qmd":     "---\norder: 4\n---\n# Fourth\n",
		"chapter2/fourth/one/index.qmd": "---\norder: 1\n---\n# One\n",
		"chapter2/fourth/one/deep.qmd":  "---\norder: 1\n---\n# Deep\n",
	} {
		p := filepath.Join(root, name)
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func checkNumbers(t *testing.T, got, want map[string]string) {
	t.Helper()
	for path, w := range want {
		if n, ok := got[path]; !ok || n != w {
			t.Errorf("%s: number %q (listed: %v), want %q", path, n, ok, w)
		}
	}
}

// Issue #205: the tree numbers its pages as the output does, when a
// format numbers headings: "Part 1" for a section, "Chapter 1" for a
// chapter, "1.1" below it.
func TestTreeNumbersAsTheOutput(t *testing.T) {
	srv, root := testServer(t)
	numberedFixture(t, root)
	writeConfig(t, root, strings.Replace(testConfig, "docx: {type: docx}",
		"docx: {type: docx, section_prefix: true, chapter_prefix: true, numbered_headings: true}", 1))
	checkNumbers(t, treeNumbers(t, get(t, srv, "/tree").Body.String()), map[string]string{
		"index.qmd":                     "",
		"chapter2/second.qmd":           "Part 1",
		"chapter2/third.qmd":            "Part 2",
		"chapter2/broken.qmd":           "Part 3",
		"chapter2/fourth/index.qmd":     "Part 4",
		"chapter2/fourth/one/index.qmd": "Chapter 1",
		"chapter2/fourth/one/deep.qmd":  "1.1",
		"chapter2/loose.qmd":            "", // ⚠ instead
	})
}

// With chapters_per_part, the tree shows a chapter's number within its
// section, as the output does (issue #207).
func TestTreeNumbersChaptersPerPart(t *testing.T) {
	srv, root := testServer(t)
	numberedFixture(t, root)
	writeConfig(t, root, strings.Replace(testConfig, "docx: {type: docx}",
		"docx: {type: docx, chapter_prefix: true, numbered_headings: true, chapters_per_part: true}", 1))
	checkNumbers(t, treeNumbers(t, get(t, srv, "/tree").Body.String()), map[string]string{
		"chapter2/fourth/index.qmd":     "",
		"chapter2/fourth/one/index.qmd": "Chapter 4.1",
		"chapter2/fourth/one/deep.qmd":  "4.1.1",
	})
}

// Without a format that numbers headings, the tree numbers the sections
// 1, 2, … within each topic and the chapters 1.1, 1.2 and so on below.
func TestTreeNumbersWithoutNumberedOutput(t *testing.T) {
	srv, root := testServer(t)
	numberedFixture(t, root)
	checkNumbers(t, treeNumbers(t, get(t, srv, "/tree").Body.String()), map[string]string{
		"index.qmd":                     "",
		"chapter2/second.qmd":           "1.",
		"chapter2/third.qmd":            "2.",
		"chapter2/broken.qmd":           "3.",
		"chapter2/fourth/index.qmd":     "4.",
		"chapter2/fourth/one/index.qmd": "4.1.",
		"chapter2/fourth/one/deep.qmd":  "4.1.1.",
		"chapter2/loose.qmd":            "",
	})
}
