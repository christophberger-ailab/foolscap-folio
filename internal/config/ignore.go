package config

import (
	"cmp"
	"fmt"
	"path"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"
)

// DefaultIgnore is what folio, as Quarto, used to leave out of a project:
// every file and folder whose name starts with "_" or ".". A folio.yml
// that folio writes names it, so that a project without the setting
// leaves out nothing (issue #181).
var DefaultIgnore = []string{"_*", ".*"}

// Ignore says which paths of a project folio leaves out of renders,
// previews and folio web: those that match the project's ignore patterns,
// which follow the rules of .gitignore, and always the renders' output
// (the output folder and every format's own), _build and .git. The zero
// value leaves out _build and .git alone.
// It also knows the project's asset folders (see Asset).
type Ignore struct {
	patterns []pattern
	outputs  []string
	assets   []string
}

// pattern is one line of a .gitignore: a path, split at "/", to match
// from the project root, a leading "**" for one that matches at any depth.
type pattern struct {
	segs     []string
	neg, dir bool
}

// NewIgnore reads the gitignore patterns lines; output is the directory
// the renders write below, project-relative.
func NewIgnore(lines []string, output string) (Ignore, error) {
	var ig Ignore
	ig.addOutput(output)
	for _, l := range lines {
		l = strings.TrimSpace(l)
		if l == "" || l[0] == '#' {
			continue
		}
		var p pattern
		if l[0] == '!' {
			p.neg, l = true, l[1:]
		}
		if strings.HasSuffix(l, "/") {
			p.dir, l = true, strings.TrimRight(l, "/")
		}
		if !strings.Contains(l, "/") {
			l = "**/" + l
		}
		p.segs = strings.Split(strings.TrimPrefix(l, "/"), "/")
		for _, s := range p.segs {
			if _, err := path.Match(s, ""); err != nil {
				return Ignore{}, fmt.Errorf("ignore: bad pattern %q", l)
			}
		}
		ig.patterns = append(ig.patterns, p)
	}
	return ig, nil
}

// addOutput leaves out dir, a project-relative folder the renders write
// below; the project root itself is never left out.
func (ig *Ignore) addOutput(dir string) {
	if dir = strings.Trim(path.Clean("/"+dir), "/"); dir != "" && !slices.Contains(ig.outputs, dir) {
		ig.outputs = append(ig.outputs, dir)
	}
}

// ReadIgnore is the Ignore of the project at root, read from its
// configuration file. When the project does not load, it falls back to
// the file's ignore and output settings alone, and leaves out only what is
// always left out when these are not valid either.
func ReadIgnore(root string) Ignore {
	if c, err := Load(root); err == nil {
		return c.Skip
	}
	var c struct {
		Ignore []string `yaml:"ignore"`
		Output string   `yaml:"output"`
	}
	_ = yaml.Unmarshal(read(root), &c)
	ig, err := NewIgnore(c.Ignore, cmp.Or(c.Output, "_output"))
	if err != nil {
		ig, _ = NewIgnore(nil, cmp.Or(c.Output, "_output"))
	}
	ig.assets = ReadAssets(root).dirs()
	return ig
}

// Asset reports whether rel, a slash-separated path relative to the
// project root, is one of the project's asset folders, which hold media
// and no pages: the default assets folder for the zero Ignore.
func (ig Ignore) Asset(rel string) bool {
	dirs := ig.assets
	if dirs == nil {
		dirs = []string{DefaultAssetBase}
	}
	rel = strings.Trim(path.Clean("/"+rel), "/")
	return rel != "" && slices.Contains(dirs, rel)
}

// Match reports whether the path rel, slash-separated and relative to the
// project root, is left out; dir says whether it is a directory. As in
// .gitignore, what lies in a folder that is left out is left out too, and
// the last pattern that matches decides.
func (ig Ignore) Match(rel string, dir bool) bool {
	rel = strings.Trim(path.Clean("/"+rel), "/")
	if rel == "" {
		return false
	}
	for _, out := range append([]string{"_build"}, ig.outputs...) {
		if rel == out || strings.HasPrefix(rel, out+"/") {
			return true
		}
	}
	parts := strings.Split(rel, "/")
	for i := range parts {
		if parts[i] == ".git" || ig.matches(parts[:i+1], dir || i < len(parts)-1) {
			return true
		}
	}
	return false
}

// matches reports whether the patterns leave out the path parts.
func (ig Ignore) matches(parts []string, dir bool) bool {
	out := false
	for _, p := range ig.patterns {
		if (dir || !p.dir) && matchSegs(p.segs, parts) {
			out = !p.neg
		}
	}
	return out
}

// matchSegs reports whether the pattern segments pat match the path
// segments name, "**" any number of them. It takes time in proportion to
// len(pat)*len(name), however many "**" a pattern has: folio.yml may come
// from a repository someone else wrote.
func matchSegs(pat, name []string) bool {
	m := make([]bool, len(name)+1) // m[j]: the segments so far match name[:j]
	m[0] = true
	for _, p := range pat {
		next := make([]bool, len(name)+1)
		for j := range next {
			switch {
			case p == "**":
				next[j] = m[j] || j > 0 && next[j-1]
			case j > 0 && m[j-1]:
				next[j], _ = path.Match(p, name[j-1])
			}
		}
		m = next
	}
	return m[len(name)]
}
