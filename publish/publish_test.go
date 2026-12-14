package publish

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/christophberger-ailab/foolscap-folio/internal/config"
)

func TestMain(m *testing.M) {
	// The test binary is ssh's askpass program in TestSSHAsks.
	AskpassHelper()
	os.Exit(m.Run())
}

// project writes a project with folio.yml and a rendered output.
func project(t *testing.T, yml string) *config.Config {
	t.Helper()
	root := t.TempDir()
	write(t, filepath.Join(root, "folio.yml"), "formats: {web: {type: html}, pdf: {type: pdf}, docx: {type: docx}}\naudiences: [std]\n"+yml)
	write(t, filepath.Join(root, "guide/index.md"), "# Guide\n")
	write(t, filepath.Join(root, "_output/web/index.html"), "<h1>Home</h1>")
	write(t, filepath.Join(root, "_output/web/sub/page.html"), "<p>Page</p>")
	write(t, filepath.Join(root, "_output/pdf/book.pdf"), "%PDF")
	cfg, err := config.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	return cfg
}

func write(t *testing.T, path, s string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Error(err)
	}
	return string(b)
}

// PROCESS 1-3: a folder destination gets the output folders of its
// formats, as they stand below the output directory, which adds and
// overwrites; a relative path is the project's.
func TestFolder(t *testing.T) {
	cfg := project(t, "publish:\n  all: {type: folder, path: ../all}\n  site: {type: folder, path: ../site, formats: [web]}\n")
	dst := filepath.Join(cfg.Root, "../site/web")
	write(t, filepath.Join(dst, "index.html"), "old")
	write(t, filepath.Join(dst, "extra.txt"), "kept")
	var log bytes.Buffer
	if err := Run(context.Background(), cfg, []string{"site", "all"}, Options{Log: &log}); err != nil {
		t.Fatalf("%v\n%s", err, &log)
	}
	if got := read(t, filepath.Join(dst, "index.html")); got != "<h1>Home</h1>" {
		t.Errorf("index.html %q", got)
	}
	if got := read(t, filepath.Join(dst, "sub/page.html")); got != "<p>Page</p>" {
		t.Errorf("sub/page.html %q", got)
	}
	if got := read(t, filepath.Join(dst, "extra.txt")); got != "kept" {
		t.Errorf("extra.txt %q", got)
	}
	if got := read(t, filepath.Join(cfg.Root, "../all/pdf/book.pdf")); got != "%PDF" {
		t.Errorf("all/pdf/book.pdf %q", got)
	}
	if _, err := os.Stat(filepath.Join(cfg.Root, "../site/pdf")); err == nil {
		t.Error("site, which takes web alone, got the pdf")
	}
	if !strings.Contains(log.String(), "site") || !strings.Contains(log.String(), "all") {
		t.Errorf("log does not name the destinations:\n%s", &log)
	}
}

// PROCESS 1, 3: nothing rendered, or a destination inside the source, is
// refused.
func TestFolderRefusals(t *testing.T) {
	cfg := project(t, "publish:\n  none: {type: folder, path: ../x, formats: [docx]}\n  inside: {type: folder, path: _output/web/copy}\n")
	for name, want := range map[string]string{"none": "render first", "inside": "inside"} {
		err := Run(context.Background(), cfg, []string{name}, Options{Log: &bytes.Buffer{}})
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: err %v, want one saying %q", name, err, want)
		}
	}
	if _, err := os.Stat(filepath.Join(cfg.Root, "_output/web/copy")); err == nil {
		t.Error("published into the source")
	}
}

// COMMAND 4-5: an unknown name publishes nothing; a failing destination
// does not stop the others.
func TestNames(t *testing.T) {
	cfg := project(t, "publish:\n  a: {type: folder, path: ../a}\n  bad: {type: folder, path: ../b, formats: [docx]}\n")
	err := Run(context.Background(), cfg, []string{"a", "nope"}, Options{Log: &bytes.Buffer{}})
	if err == nil || !strings.Contains(err.Error(), `"nope"`) || !strings.Contains(err.Error(), "a, bad") {
		t.Errorf("unknown name: err %v", err)
	}
	if _, err := os.Stat(filepath.Join(cfg.Root, "../a")); err == nil {
		t.Error("published although a name was unknown")
	}
	if err := Run(context.Background(), cfg, nil, Options{Log: &bytes.Buffer{}}); err == nil {
		t.Error("no destination named, no error")
	}
	err = Run(context.Background(), cfg, []string{"bad", "a"}, Options{Log: &bytes.Buffer{}})
	if err == nil || !strings.Contains(err.Error(), "1 of 2") {
		t.Errorf("one failing: err %v", err)
	}
	if got := read(t, filepath.Join(cfg.Root, "../a/web/index.html")); got != "<h1>Home</h1>" {
		t.Errorf("a was not published after bad failed: %q", got)
	}
}

// fakeSSH puts an ssh on PATH that records its arguments and runs the
// remote command locally, with $HOST standing for the host it was given.
// before runs ahead of the command.
func fakeSSH(t *testing.T, before string) (args string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the fake ssh is a shell script")
	}
	bin := t.TempDir()
	args = filepath.Join(bin, "args")
	write(t, filepath.Join(bin, "ssh"), "#!/bin/sh\nprintf '%s\\n' \"$@\" > "+args+"\n"+before+"\nwhile [ \"$1\" != -- ]; do shift; done\nshift 2\nexec sh -c \"$1\"\n")
	os.Chmod(filepath.Join(bin, "ssh"), 0o755)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	return args
}

// PROCESS 4: an ssh destination is written through one ssh call that
// unpacks a tar stream; the path is quoted for the remote shell.
func TestSSH(t *testing.T) {
	args := fakeSSH(t, "")
	remote := filepath.Join(t.TempDir(), "it's here")
	cfg := project(t, "publish:\n  site: {type: ssh, host: me@example.com, path: \""+remote+"\", formats: [web]}\n")
	var log bytes.Buffer
	if err := Run(context.Background(), cfg, []string{"site"}, Options{Log: &log}); err != nil {
		t.Fatalf("%v\n%s", err, &log)
	}
	if got := read(t, filepath.Join(remote, "web/sub/page.html")); got != "<p>Page</p>" {
		t.Errorf("sub/page.html %q", got)
	}
	if got := read(t, args); !strings.Contains(got, "--\nme@example.com\n") {
		t.Errorf("ssh called with %q", got)
	}
}

// WEB 3: what ssh asks goes to Ask, and the answer back to ssh.
func TestSSHAsks(t *testing.T) {
	fakeSSH(t, `[ "$("$SSH_ASKPASS" "Password:")" = secret ] || { echo denied >&2; exit 255; }`)
	cfg := project(t, "publish:\n  site: {type: ssh, host: example.com, path: \""+t.TempDir()+"\"}\n")
	var asked []string
	ask := func(answer string, ok bool) Options {
		asked = nil
		return Options{Log: &bytes.Buffer{}, Ask: func(prompt string) (string, bool) {
			asked = append(asked, prompt)
			return answer, ok
		}}
	}
	if err := Run(context.Background(), cfg, []string{"site"}, ask("secret", true)); err != nil {
		t.Errorf("right answer: %v", err)
	}
	if len(asked) != 1 || asked[0] != "Password:" {
		t.Errorf("asked %q", asked)
	}
	for _, o := range []Options{ask("wrong", true), ask("", false)} {
		if err := Run(context.Background(), cfg, []string{"site"}, o); err == nil {
			t.Error("wrong or no answer, no error")
		}
	}
}

// PROCESS 1-1: what lacks a render is known before publishing, with the
// formats a render must produce for it.
func TestUnrendered(t *testing.T) {
	cfg := project(t, "publish:\n  site: {type: folder, path: ../s, formats: [web]}\n  docs: {type: folder, path: ../d, formats: [docx]}\n  more: {type: folder, path: ../m, formats: [docx, pdf]}\n  all: {type: folder, path: ../a}\n")
	dests, formats := Unrendered(cfg, []string{"site", "docs", "nope", "more", "all"})
	if strings.Join(dests, ",") != "docs" || strings.Join(formats, ",") != "docx" {
		t.Errorf("got %q for %q", dests, formats)
	}
	os.RemoveAll(filepath.Join(cfg.Root, "_output"))
	dests, formats = Unrendered(cfg, []string{"all", "site"})
	if strings.Join(dests, ",") != "all,site" || strings.Join(formats, ",") != "web,pdf,docx" {
		t.Errorf("got %q for %q", dests, formats)
	}
}
