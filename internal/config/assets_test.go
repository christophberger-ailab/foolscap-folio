package config

import (
	"strings"
	"testing"
)

// The asset folders default to assets/<kind>; base moves them all, an
// entry with a leading slash is rooted in the project, one without lies
// below base, and both the list form of the issue and a plain map are
// read (issue #209).
func TestAssets(t *testing.T) {
	def := Assets{Base: "assets", Fonts: "assets/fonts", Images: "assets/images", Logos: "assets/logos", Styles: "assets/styles", Templates: "assets/templates"}
	for yml, want := range map[string]Assets{
		"":                         def,
		"assets:\n":                def,
		"assets:\n  - base: /\n":   {Base: ".", Fonts: "fonts", Images: "images", Logos: "logos", Styles: "styles", Templates: "templates"},
		"assets: {base: media/}\n": {Base: "media", Fonts: "media/fonts", Images: "media/images", Logos: "media/logos", Styles: "media/styles", Templates: "media/templates"},
		"assets: {images: pics}\n": {Base: "assets", Fonts: "assets/fonts", Images: "assets/pics", Logos: "assets/logos", Styles: "assets/styles", Templates: "assets/templates"},
		"assets:\n  - base: attachments\n  - templates: tmpl\n  - styles: /static/css\n": {
			Base: "attachments", Fonts: "attachments/fonts", Images: "attachments/images", Logos: "attachments/logos", Styles: "static/css", Templates: "attachments/tmpl"},
		"assets: {base: /a/b, fonts: ../f, logos: '/'}\n": {Base: "a/b", Fonts: "a/f", Images: "a/b/images", Logos: ".", Styles: "a/b/styles", Templates: "a/b/templates"},
	} {
		c, err := Parse(t.TempDir(), FileName, []byte(yml+"topics: {a: {}}\n"))
		if err != nil {
			t.Errorf("%q: %v", yml, err)
			continue
		}
		if c.Assets != want {
			t.Errorf("%q: assets = %+v, want %+v", yml, c.Assets, want)
		}
	}
	c, err := Load(t.TempDir())
	if err != nil || c.Assets != def {
		t.Errorf("without folio.yml: assets = %+v, %v", c.Assets, err)
	}
	if got := c.Assets.StyleDir(); got != "assets/styles/folio" {
		t.Errorf("StyleDir = %q", got)
	}
}

// A path that leaves the project tree, and an entry folio does not know,
// are errors.
func TestAssetsRejected(t *testing.T) {
	for yml, want := range map[string]string{
		"assets:\n  - base: ../attackers-dir/\n":        "outside the project",
		"assets:\n  - styles: /../malicious-scripts/\n": "outside the project",
		"assets: {base: a, images: ../../x}\n":          "outside the project",
		`assets: {base: '..\x'}` + "\n":                 "outside the project",
		"assets: {scripts: js}\n":                       "unknown entry",
		"assets:\n  - base: a\n  - base: b\n":           "twice",
		"assets: [a]\n":                                 "assets",
	} {
		_, err := Parse(t.TempDir(), FileName, []byte(yml))
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: err = %v, want %q", yml, err, want)
		}
	}
}

// ReadAssets reads the folders from the configuration file alone, and
// falls back to the defaults when the setting is broken.
func TestReadAssets(t *testing.T) {
	root := project(t, "assets: {base: media}\n")
	if got := ReadAssets(root).Images; got != "media/images" {
		t.Errorf("images = %q", got)
	}
	root = project(t, "assets: {base: ../x}\n")
	if got := ReadAssets(root).Images; got != "assets/images" {
		t.Errorf("broken setting: images = %q", got)
	}
}

// The asset folders are no content: Ignore.Asset names them, the project
// root never.
func TestIgnoreAsset(t *testing.T) {
	var zero Ignore
	if !zero.Asset("assets") || zero.Asset("a/assets") {
		t.Error("the zero Ignore does not name the default assets folder alone")
	}
	root := project(t, "assets:\n  - base: /\n  - styles: /static/css\n")
	ig := ReadIgnore(root)
	for rel, want := range map[string]bool{"": false, ".": false, "images": true, "static/css": true, "static": false, "assets": false} {
		if got := ig.Asset(rel); got != want {
			t.Errorf("Asset(%q) = %v, want %v", rel, got, want)
		}
	}
	c, err := Load(project(t, "assets: {base: media}\ntopics: {a: {}}\n", "a", "media"))
	if err != nil {
		t.Fatal(err)
	}
	if !c.Skip.Asset("media") || c.Skip.Asset("assets") {
		t.Error("the loaded configuration's Skip does not name its asset folders")
	}
	if got := c.Topics.Names(); len(got) != 1 {
		t.Errorf("topics %q", got)
	}
}
