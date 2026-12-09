package config

import (
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// The built-in today is the current date, YYYY-MM-DD, for {today} in
// folio.yml and {{today}} in the content (#223).
func TestVarsToday(t *testing.T) {
	before := time.Now().Format(time.DateOnly)
	got, err := Selection{Config: &Config{}, Format: Format{File: "{today}"}}.FileStem()
	if err != nil {
		t.Fatal(err)
	}
	if after := time.Now().Format(time.DateOnly); got != before && got != after {
		t.Errorf("today = %q, want %q", got, after)
	}
}

// Top-level vars resolve in a format's dir (#237).
func TestTopLevelVars(t *testing.T) {
	root := project(t, `
vars:
  output-dir: "_output"
formats:
  dbook: {type: docx, dir: "{output-dir}/dbook"}
`, "a")
	c, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}
	sels, err := c.Expand(Request{})
	if err != nil {
		t.Fatal(err)
	}
	if dir, err := sels[0].OutputDir(); err != nil || dir != filepath.Join(root, "_output", "dbook") {
		t.Errorf("dir = %q, %v", dir, err)
	}
}

// A list item without a space after its dash is a string, not a list; the
// error says so instead of yaml's truncated "cannot unmarshal" (#237).
func TestListWithoutSpaceAfterDash(t *testing.T) {
	for _, yml := range []string{
		"formats:\n  dbook:\n    type: docx\n    show:\n      -explanation\n",
		"audiences:\n  pol:\n    show: -explanation\n",
		"topics:\n  a: {formats: -web}\n",
		"ignore: -drafts\n",
	} {
		_, err := Load(project(t, yml, "a"))
		if err == nil || !strings.Contains(err.Error(), "want a list") || !strings.Contains(err.Error(), "space after the dash") {
			t.Errorf("%q: err = %v", yml, err)
		}
	}
}
