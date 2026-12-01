package main

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

// TestMain lets the test binary stand in for folio: run with FOLIO_RUN_MAIN
// set, it is folio.
func TestMain(m *testing.M) {
	if os.Getenv("FOLIO_RUN_MAIN") != "" {
		os.Args = append(os.Args[:1], strings.Fields(os.Getenv("FOLIO_ARGS"))...)
		main()
		os.Exit(0)
	}
	os.Exit(m.Run())
}

// folio runs main with args and returns its stdout and exit code.
func folio(t *testing.T, args string) (string, int) {
	t.Helper()
	cmd := exec.Command(os.Args[0])
	cmd.Env = append(os.Environ(), "FOLIO_RUN_MAIN=1", "FOLIO_ARGS="+args)
	cmd.Dir = t.TempDir()
	out, err := cmd.Output()
	if ee, ok := err.(*exec.ExitError); ok {
		return string(out), ee.ExitCode()
	} else if err != nil {
		t.Fatal(err)
	}
	return string(out), 0
}

func TestHelpIsTheSameWithAndWithoutFlag(t *testing.T) {
	plain, code := folio(t, "")
	if code != 0 {
		t.Fatalf("folio exits %d", code)
	}
	for _, want := range []string{"init", "lint", "render", "web", "preview", "migrate", "upgrade", "update", "Available global flags:", "--project"} {
		if !strings.Contains(plain, want) {
			t.Errorf("folio's help lacks %q:\n%s", want, plain)
		}
	}
	for _, gone := range []string{"chapters", "insert", "flatten"} {
		if strings.Contains(plain, gone) {
			t.Errorf("folio's help still lists %q:\n%s", gone, plain)
		}
	}
	if strings.Contains(plain, "--addr") {
		t.Errorf("folio's help lists web's own --addr:\n%s", plain)
	}
	for _, args := range []string{"--help", "-h", "help"} {
		if got, code := folio(t, args); got != plain || code != 0 {
			t.Errorf("folio %s (exit %d) differs from folio:\n%s", args, code, got)
		}
	}
}

func TestCommandHelpListsCommandFlags(t *testing.T) {
	viaHelp, _ := folio(t, "help web")
	if !strings.Contains(viaHelp, "--addr") {
		t.Errorf("folio help web lacks --addr:\n%s", viaHelp)
	}
	for _, args := range []string{"web --help", "-p . web -h"} {
		if got, code := folio(t, args); got != viaHelp || code != 0 {
			t.Errorf("folio %s (exit %d) differs from folio help web:\n%s", args, code, got)
		}
	}
}

// render and preview both take --draft (spec-render.yaml DRAFT).
func TestDraftFlag(t *testing.T) {
	for _, cmd := range []string{"render", "preview"} {
		if help, _ := folio(t, "help "+cmd); !strings.Contains(help, "--draft") {
			t.Errorf("folio help %s lacks --draft:\n%s", cmd, help)
		}
	}
}

func TestWrongCommandLinesFail(t *testing.T) {
	for _, args := range []string{"bogus", "chapters", "chapters insert x", "flatten x", "lint --addr x"} {
		if _, code := folio(t, args); code != 1 {
			t.Errorf("folio %s exits %d, want 1", args, code)
		}
	}
}

func TestInitWritesConfig(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(dir+"/guide", 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dir+"/guide/index.md", []byte("# Guide\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if out, code := folio(t, "-p "+dir+" init"); code != 0 || !strings.Contains(out, "wrote") {
		t.Fatalf("folio init exits %d:\n%s", code, out)
	}
	if _, code := folio(t, "-p "+dir+" init"); code != 1 {
		t.Errorf("second folio init exits %d, want 1", code)
	}
	if _, code := folio(t, "-p "+dir+" init --force"); code != 0 {
		t.Errorf("folio init --force exits %d, want 0", code)
	}
}

// spec-publish.yaml COMMAND: `folio publish` publishes to the destinations
// named; an unknown one fails.
func TestPublish(t *testing.T) {
	dir := t.TempDir()
	for name, s := range map[string]string{
		"folio.yml":              "publish:\n  Here: {type: folder, path: out}\n",
		"guide/index.md":         "# Guide\n",
		"_output/web/index.html": "<h1>Guide</h1>",
	} {
		os.MkdirAll(dir+"/"+name[:strings.LastIndex(name, "/")+1], 0o755)
		if err := os.WriteFile(dir+"/"+name, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if _, code := folio(t, "-p "+dir+" publish Nowhere"); code != 1 {
		t.Errorf("folio publish Nowhere exits %d, want 1", code)
	}
	if _, code := folio(t, "-p "+dir+" publish Here"); code != 0 {
		t.Fatalf("folio publish Here exits %d", code)
	}
	if _, err := os.Stat(dir + "/out/web/index.html"); err != nil {
		t.Error(err)
	}
}
