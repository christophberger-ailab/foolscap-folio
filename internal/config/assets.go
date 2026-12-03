package config

import (
	"cmp"
	"fmt"
	"os"
	"path"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"
)

// DefaultAssetBase is the folder of a project's assets unless folio.yml
// names another.
const DefaultAssetBase = "assets"

// Assets are the folders of the project's assets (issue #209). In
// folio.yml, `base` is relative to the project root, with or without a
// leading slash; any other entry is below base, or rooted in the project
// when it starts with a slash, and is named like its key when it is not
// given. Once read, each is project-relative, slash-separated and clean,
// "." for the project root.
type Assets struct {
	Base      string `yaml:"base"`
	Fonts     string `yaml:"fonts"`
	Images    string `yaml:"images"`
	Logos     string `yaml:"logos"`
	Styles    string `yaml:"styles"`
	Templates string `yaml:"templates"`
}

// kinds are the asset folders below base, by their keys in folio.yml.
func (a *Assets) kinds() []struct {
	key string
	p   *string
} {
	return []struct {
		key string
		p   *string
	}{{"fonts", &a.Fonts}, {"images", &a.Images}, {"logos", &a.Logos}, {"styles", &a.Styles}, {"templates", &a.Templates}}
}

// resolve turns the folders as written into project-relative paths, and
// rejects one that leaves the project tree.
func (a *Assets) resolve() error {
	base, err := inProject(cmp.Or(a.Base, DefaultAssetBase))
	if err != nil {
		return fmt.Errorf("assets: base: %w", err)
	}
	a.Base = base
	for _, k := range a.kinds() {
		p := strings.ReplaceAll(cmp.Or(*k.p, k.key), `\`, "/")
		if !strings.HasPrefix(p, "/") {
			p = base + "/" + p
		}
		if *k.p, err = inProject(p); err != nil {
			return fmt.Errorf("assets: %s: %w", k.key, err)
		}
	}
	return nil
}

// inProject cleans p, a path relative to the project root with or
// without a leading slash, and fails when it points outside the project.
func inProject(p string) (string, error) {
	clean := path.Clean(strings.TrimLeft(strings.ReplaceAll(p, `\`, "/"), "/"))
	if clean == ".." || strings.HasPrefix(clean, "../") {
		return "", fmt.Errorf("%q points outside the project", p)
	}
	return clean, nil
}

// dirs are the distinct asset folders, the project root left out.
func (a Assets) dirs() []string {
	var out []string
	for _, d := range []string{a.Base, a.Fonts, a.Images, a.Logos, a.Styles, a.Templates} {
		if d != "." && !slices.Contains(out, d) {
			out = append(out, d)
		}
	}
	return out
}

// StyleDir is the project's folder of folio's own stylesheets: the ones
// the web UI's preview offers, and all.css (or all.scss), which a website
// of every topic links.
func (a Assets) StyleDir() string { return path.Join(a.Styles, "folio") }

// ReadAssets is the Assets of the project at root, read from its
// configuration file alone; the defaults when the file has no valid
// setting.
func ReadAssets(root string) Assets {
	var c struct {
		Assets Assets `yaml:"assets"`
	}
	if p := Find(root); p != "" {
		if data, err := os.ReadFile(p); err == nil && yaml.Unmarshal(data, &c) != nil {
			c.Assets = Assets{}
		}
	}
	if c.Assets.resolve() != nil {
		c.Assets = Assets{}
		_ = c.Assets.resolve() // the defaults are always in the project
	}
	return c.Assets
}
