package config

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// folio.yml may be written _folio.yml, folio.yaml or _folio.yaml (#215).
func TestFileNameVariants(t *testing.T) {
	for _, name := range []string{"folio.yml", "_folio.yml", "folio.yaml", "_folio.yaml"} {
		root := project(t, "", "a")
		os.WriteFile(filepath.Join(root, name), []byte("title: T\n"), 0o644)
		c, err := Load(root)
		if err != nil {
			t.Fatal(err)
		}
		if c.Title != "T" || filepath.Base(c.Path) != name {
			t.Errorf("%s: title %q path %q", name, c.Title, c.Path)
		}
		if !IsFileName(name) {
			t.Errorf("IsFileName(%q) = false", name)
		}
	}
}

// An entry of folio-local.yml wins over the same entry of folio.yml; maps
// are merged key by key, so what the local file leaves out stays (#215).
func TestLocalConfig(t *testing.T) {
	for _, name := range []string{"folio-local.yml", "_folio-local.yml", "folio-local.yaml", "_folio-local.yaml"} {
		root := project(t, "title: T\noutput: out\nweb: {baseurl: 0.0.0.0, port: 8200}\nformats:\n  web: {}\n  pdf: {}\n", "a")
		os.WriteFile(filepath.Join(root, name), []byte("output: /mine\nweb: {port: 9000}\npreview: {port: 9001}\n"), 0o644)
		c, err := Load(root)
		if err != nil {
			t.Fatal(err)
		}
		if c.Title != "T" || c.Output != "/mine" || c.Web != (Web{BaseURL: "0.0.0.0", Port: 9000}) || c.Preview.Port != 9001 || len(c.Formats) != 2 {
			t.Errorf("%s: title %q output %q web %+v preview %+v formats %d", name, c.Title, c.Output, c.Web, c.Preview, len(c.Formats))
		}
		if !IsFileName(name) {
			t.Errorf("IsFileName(%q) = false", name)
		}
	}
}

// A local file alone overrides the defaults; one that is no valid
// configuration is an error that names it.
func TestLocalConfigAloneAndBroken(t *testing.T) {
	root := project(t, "", "a")
	os.WriteFile(filepath.Join(root, "folio-local.yml"), []byte("web: {port: 9000}\n"), 0o644)
	c, err := Load(root)
	if err != nil || c.Web.Port != 9000 || len(c.Topics) != 1 {
		t.Errorf("alone: %+v, %d topics, %v", c.Web, len(c.Topics), err)
	}
	for _, bad := range []string{"web: {host: x}\n", "web: [\n"} {
		os.WriteFile(filepath.Join(root, "folio-local.yml"), []byte(bad), 0o644)
		if _, err := Load(root); err == nil {
			t.Errorf("%q was accepted", bad)
		}
	}
}

// ReadIgnore sees the local file's output directory.
func TestReadIgnoreLocal(t *testing.T) {
	root := project(t, "output: out\n", "a")
	os.WriteFile(filepath.Join(root, "folio-local.yml"), []byte("output: mine\n"), 0o644)
	ig := ReadIgnore(root)
	if !ig.Match("mine/x", false) || ig.Match("out/x", false) {
		t.Error("ReadIgnore does not take the local output directory")
	}
}

// Files lists every configuration file of a project, the one read first,
// then the others in the order Find tries them, the local ones last (#222).
func TestFiles(t *testing.T) {
	root := project(t, "", "a")
	if got := Files(root); len(got) != 0 {
		t.Errorf("no files: %q", got)
	}
	for _, name := range []string{"folio-local.yaml", "_folio.yml", "folio.yml", "qm.yml"} {
		os.WriteFile(filepath.Join(root, name), []byte("title: T\n"), 0o644)
	}
	want := []string{"folio.yml", "_folio.yml", "qm.yml", "folio-local.yaml"}
	if got := Files(root); !slices.Equal(got, want) {
		t.Errorf("Files = %q, want %q", got, want)
	}
}

// CheckLocal reads a local file's text over the project's main file, the
// way Load does, without writing it (#222).
func TestCheckLocal(t *testing.T) {
	root := project(t, "title: T\nformats:\n  web: {}\n", "a")
	if err := CheckLocal(root, []byte("web: {port: 9000}\n")); err != nil {
		t.Errorf("valid local file refused: %v", err)
	}
	for _, bad := range []string{"web: {host: x}\n", "web: [\n", "formats:\n  x: {type: exe}\n"} {
		if err := CheckLocal(root, []byte(bad)); err == nil {
			t.Errorf("%q was accepted", bad)
		}
	}
	os.WriteFile(filepath.Join(root, "folio.yml"), []byte("nosuchkey: 1\n"), 0o644)
	if err := CheckLocal(root, []byte("web: {port: 9000}\n")); err == nil {
		t.Error("a broken main file went unnoticed")
	}
}
