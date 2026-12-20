// Package config reads folio.yml, the one file that configures a folio project:
// its output formats, its audiences, and its topics.
//
// A minimal project needs no configuration at all: without folio.yml every
// top-level content folder is a topic, there is one audience, and the
// format is a website. Everything in the file only
// states what differs from those defaults:
//
//	title: IT-Handbuch
//	lang: de
//	formats:
//	  web:     {type: html}
//	  handout: {type: [docx, pdf], toc: true, template: assets/templates/Template.docx, show: [explanation]}
//	audiences:
//	  std: {}
//	  admin: {show: [admin], vars: {suffix: _ADMIN}}
//	topics:
//	  onboarding: {cover: "assets/covers/onboarding{suffix}.png"}
//	  sysadmin:  {folder: systemadministration, audiences: [std]}
//	web:
//	  baseurl: localhost
//	  port: 8200
//	preview:
//	  port: 8300
//
// A render addresses one point of the topic × format × audience matrix. The
// selected format and audience decide which conditional blocks of the
// content survive (see Selection.Shows).
package config

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// FileName is the configuration file in the project root.
const FileName = "folio.yml"

// LegacyFileName is what FileName was called before the tool was named
// folio. A project that still has one is read from it, so that renaming
// the file is the user's to do when it suits them; folio.yml wins when a
// project has both.
const LegacyFileName = "qm.yml"

// LocalName is the base name of the local configuration file, which is
// meant to stay out of version control: an entry in it wins over the
// same entry in folio.yml (issue #215).
const LocalName = "folio-local"

// variants are the names a configuration file of base name b may have.
func variants(b string) []string {
	return []string{b + ".yml", "_" + b + ".yml", b + ".yaml", "_" + b + ".yaml"}
}

// names are the configuration file names, in the order Find tries them.
var names = append(variants("folio"), LegacyFileName)

// Find returns the path of the configuration file in dir — folio.yml,
// _folio.yml, folio.yaml, _folio.yaml, or else the legacy qm.yml — or ""
// when dir has none.
func Find(dir string) string { return find(dir, names) }

// FindLocal returns the path of the local configuration file in dir —
// folio-local.yml or one of its variants — or "" when dir has none.
func FindLocal(dir string) string { return find(dir, variants(LocalName)) }

// Files returns the base names of every configuration file in dir, in the
// order Find tries them, so the one it returns comes first, and the local
// ones last.
func Files(dir string) []string {
	var out []string
	for _, name := range append(slices.Clone(names), variants(LocalName)...) {
		if st, err := os.Stat(filepath.Join(dir, name)); err == nil && !st.IsDir() {
			out = append(out, name)
		}
	}
	return out
}

func find(dir string, names []string) string {
	for _, name := range names {
		p := filepath.Join(dir, name)
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return p
		}
	}
	return ""
}

// IsFileName reports whether name is the base name of a project
// configuration file, current, legacy or local.
func IsFileName(name string) bool {
	return slices.Contains(names, name) || IsLocal(name)
}

// IsLocal reports whether name is the base name of a local configuration
// file.
func IsLocal(name string) bool { return slices.Contains(variants(LocalName), name) }

// Output types a format can produce.
const (
	TypeHTML = "html"
	TypeDOCX = "docx"
	TypePDF  = "pdf"
)

// Config is the parsed folio.yml.
type Config struct {
	// Root is the project directory, absolute.
	Root string `yaml:"-"`
	// Path is the file the configuration was read from, or "" when the
	// project has none and runs on defaults.
	Path string `yaml:"-"`

	Title string `yaml:"title"`
	Lang  string `yaml:"lang"`
	// CalloutTitles are the user's own callout titles by language and
	// type. They are not the project's but the user's: they come from
	// folio's settings file (config.cue), which whoever loads the
	// project puts here.
	CalloutTitles map[string]map[string]string `yaml:"-"`
	// Strings are the user's own wording of the texts folio puts into a
	// render, by language and key (see DefaultStrings), which folio's
	// settings file (config.cue) holds too.
	Strings map[string]map[string]string `yaml:"-"`
	// TodoMarks are the user's marks of a todo, which a draft shows
	// (see markdown.TodoPattern), from folio's settings file too; nil
	// for folio's own.
	TodoMarks []string `yaml:"-"`
	// UserBrand is the path of the user's _brand.yml, beside folio's
	// settings file, which styles a project that has no brand file of its
	// own; "" for none. Whoever loads the project puts it here.
	UserBrand string `yaml:"-"`
	// Output is the directory every format writes below, project-relative.
	// Default "_output".
	Output string `yaml:"output"`
	// Vars are the variables `{{< var name >}}` and `{name}` placeholders
	// resolve against. Formats, audiences and topics add their own.
	Vars map[string]string `yaml:"vars"`
	// Footer is the text at the foot of every page of a website, in
	// Markdown, with {name} placeholders; a format may have its own.
	Footer string `yaml:"footer"`
	// Ignore lists gitignore patterns of the paths renders, previews and
	// folio web leave out (issue #181); none by default, but a folio.yml
	// that folio writes names DefaultIgnore. Skip is what they make of
	// it, with the output directory added.
	Ignore List   `yaml:"ignore"`
	Skip   Ignore `yaml:"-"`
	// Assets are the folders of the project's media, stylesheets, fonts,
	// logos and templates (issue #209); below "assets" by default.
	Assets Assets `yaml:"assets"`

	Formats   Entries[Format]   `yaml:"formats"`
	Audiences Entries[Audience] `yaml:"audiences"`
	Topics    Entries[Topic]    `yaml:"topics"`
	// Bundles render several topics as one, each a volume of it.
	Bundles Entries[Bundle] `yaml:"bundles"`

	Web     Web `yaml:"web"`
	Preview Web `yaml:"preview"`

	// Publish are the destinations `folio publish` copies the output to.
	Publish Entries[Destination] `yaml:"publish"`
}

// Web is where a server listens when it is started on this project: the
// web section for `folio web`, the preview section for `folio preview`.
// Unlike the rest of the file it is not about rendering, but it is the
// project's: two projects served side by side each keep their own port.
type Web struct {
	// BaseURL is the host name or IP address, one of this machine alone
	// (see LocalAddr). Default "localhost".
	BaseURL string `yaml:"baseurl"`
	// Port is the TCP port. Default 8199 for web, 8198 for preview.
	Port int `yaml:"port"`
}

// DefaultWeb and DefaultPreview are the listen addresses of a project that
// names none. The preview's port is one below folio web's, so both can run
// side by side without either searching.
var (
	DefaultWeb     = Web{BaseURL: "localhost", Port: 8199}
	DefaultPreview = Web{BaseURL: "localhost", Port: 8198}
)

// LocalAddr is the address w names, for a server to listen on. A project may
// come from anyone, so it cannot open folio to other machines, which only
// the command line can: a host that is not this machine alone gives way to
// localhost, and the error says so.
func (w Web) LocalAddr() (string, error) {
	var err error
	if !IsLoopback(w.BaseURL) {
		err = fmt.Errorf("only --addr can serve other machines, so the baseurl %q of folio.yml is ignored", w.BaseURL)
		w.BaseURL = "localhost"
	}
	return net.JoinHostPort(w.BaseURL, strconv.Itoa(w.Port)), err
}

// IsLoopback reports whether host is reachable from this machine alone.
func IsLoopback(host string) bool {
	ip := net.ParseIP(host)
	return strings.EqualFold(host, "localhost") || ip != nil && ip.IsLoopback()
}

// complete fills in what the section named key leaves out from def and
// checks the port.
func (w *Web) complete(key string, def Web) error {
	if w.BaseURL == "" {
		w.BaseURL = def.BaseURL
	}
	if w.Port == 0 {
		w.Port = def.Port
	}
	if w.Port < 1 || w.Port > 65535 {
		return fmt.Errorf("%s: port %d is not a TCP port (want 1 to 65535)", key, w.Port)
	}
	return nil
}

// Format is how a render is produced.
type Format struct {
	Name string `yaml:"-"`
	// Type is what the format writes: html, docx, pdf, or a list of them
	// (docx and pdf from the same document).
	Type StringList `yaml:"type"`
	// Show lists the conditional classes this format keeps.
	Show List `yaml:"show"`
	// TOC adds a table of contents to a document.
	TOC bool `yaml:"toc"`
	// SectionPrefix and ChapterPrefix put "Part n" and "Chapter n", in
	// the project's language, before the titles of a document's sections
	// and chapters.
	SectionPrefix bool `yaml:"section_prefix"`
	ChapterPrefix bool `yaml:"chapter_prefix"`
	// NumberedHeadings numbers a document's chapters and the headings
	// below them: "1.2 Title". A website numbers each topic as its book.
	NumberedHeadings bool `yaml:"numbered_headings"`
	// ChaptersPerPart numbers the chapters within each section, after
	// the section's number: "Chapter 2.1", "2.1.3 Title" (issue #207).
	ChaptersPerPart bool `yaml:"chapters_per_part"`
	// NumberedFigures numbers the figures, "Figure 3: Caption", through
	// a document or a website's topic.
	NumberedFigures bool `yaml:"numbered_figures"`
	// Template is a reference DOCX whose styles, page setup, headers and
	// footers the DOCX output uses.
	Template string `yaml:"template"`
	// Dir is the output directory, project-relative or absolute; it
	// replaces Config.Output (issue #211). Default: the format's name
	// below Config.Output. May contain placeholders.
	Dir string `yaml:"dir"`
	// File is the file name stem of a document. Default "{topic}", plus
	// "-{audience}" when the project has more than one audience. May
	// contain placeholders.
	File string `yaml:"file"`
	// CSS lists project-relative stylesheets a website links after its
	// own. They are copied verbatim, so an .scss file must be plain CSS.
	// May contain placeholders.
	CSS List `yaml:"css"`
	// Footer replaces the project's page footer for this format.
	Footer string `yaml:"footer"`
	// Subpages ends every page of a website that has subpages in their
	// table, unless the page places it with a subpages block (issue #255).
	Subpages bool `yaml:"subpages"`
	// Topics and Audiences restrict the matrix from the format's side.
	Topics    List              `yaml:"topics"`
	Audiences List              `yaml:"audiences"`
	Vars      map[string]string `yaml:"vars"`
}

// Audience is for whom a render is made.
type Audience struct {
	Name string `yaml:"-"`
	// Title is the label the web UI shows. Default: the name.
	Title string `yaml:"title"`
	// Show lists the conditional classes this audience keeps. The
	// audience's own name is always one of them.
	Show List              `yaml:"show"`
	Vars map[string]string `yaml:"vars"`
}

// Topic is what a render contains: one content folder.
type Topic struct {
	Name string `yaml:"-"`
	// Folder is the content folder, project-relative. Default: the name.
	Folder string `yaml:"folder"`
	// Title overrides the title of the folder's index page.
	Title string `yaml:"title"`
	// Cover is a PNG put in front of a document. May contain placeholders.
	Cover string `yaml:"cover"`
	// Formats and Audiences restrict the matrix from the topic's side.
	Formats   List              `yaml:"formats"`
	Audiences List              `yaml:"audiences"`
	Vars      map[string]string `yaml:"vars"`
}

// Bundle is several topics rendered as one: a document with each topic
// as a volume, or a website of them alone (issue #273).
type Bundle struct {
	Name string `yaml:"-"`
	// Title and Subtitle are what the bundle's cover shows. Default title:
	// the name.
	Title    string `yaml:"title"`
	Subtitle string `yaml:"subtitle"`
	// Topics are the bundle's volumes, in order.
	Topics List `yaml:"topics"`
	// Cover is a PNG put in front of the document, as a topic's is.
	Cover string `yaml:"cover"`
	// Formats and Audiences restrict the matrix from the bundle's side.
	Formats   List              `yaml:"formats"`
	Audiences List              `yaml:"audiences"`
	Vars      map[string]string `yaml:"vars"`
}

// topic is what a selection of the bundle has as its topic: the name, the
// title, the cover and the variables are the bundle's.
func (b Bundle) topic() Topic {
	return Topic{Name: b.Name, Title: b.Title, Cover: b.Cover, Vars: b.Vars}
}

// Has reports whether the format writes type t.
func (f Format) Has(t string) bool { return slices.Contains(f.Type, t) }

// IsWeb reports whether the format is a website.
func (f Format) IsWeb() bool { return f.Has(TypeHTML) }

// Load reads root/folio.yml (or a legacy root/qm.yml). A project without one gets the defaults
// (see looseTree for a tree that is not laid out as topics); any
// other problem — a parse error, an unknown key, a type qm cannot write —
// is an error.
func Load(root string) (*Config, error) {
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	path := Find(abs)
	if path == "" {
		path = filepath.Join(abs, FileName)
	}
	data, err := os.ReadFile(path)
	switch {
	case errors.Is(err, os.ErrNotExist) && FindLocal(abs) != "" && len(legacyConfig(abs)) == 0:
		return Parse(abs, "", nil)
	case errors.Is(err, os.ErrNotExist):
		// Defaults only -- unless the project is still configured for
		// Quarto, whose files folio does not read. Rendering it on the
		// defaults would quietly produce something else than it used to.
		if old := legacyConfig(abs); len(old) > 0 {
			return nil, fmt.Errorf("%s has no %s but still has the old Quarto configuration (%s), "+
				"which folio does not read; run `folio migrate` to convert it", abs, FileName, strings.Join(old, ", "))
		}
		c := &Config{Root: abs} // defaults only
		if err := c.looseTree(); err != nil {
			return nil, err
		}
		if err := c.complete(); err != nil {
			return nil, err
		}
		return c, nil
	case err != nil:
		return nil, err
	}
	return Parse(abs, path, data)
}

// Parse reads data as the configuration file at path of the project in
// root, checking it the way Load does. It is what lets a configuration
// be checked before it is written.
//
// The local configuration file in root, if there is one, is laid over
// data before it is read.
func Parse(root, path string, data []byte) (*Config, error) {
	local := FindLocal(root)
	var top []byte
	if local != "" {
		var err error
		if top, err = os.ReadFile(local); err != nil {
			return nil, err
		}
	}
	return parse(root, path, data, local, top)
}

// CheckLocal reads top as the project's local configuration file, laid
// over its main one, the way Load would, and reports what is wrong.
func CheckLocal(root string, top []byte) error {
	path := Find(root)
	var data []byte
	if path != "" {
		var err error
		if data, err = os.ReadFile(path); err != nil {
			return err
		}
	}
	local := FindLocal(root)
	if local == "" {
		local = filepath.Join(root, LocalName+".yml")
	}
	_, err := parse(root, path, data, local, top)
	return err
}

// parse reads data, the configuration file at path, with top, the local
// file at local, laid over it when local is set.
func parse(root, path string, data []byte, local string, top []byte) (*Config, error) {
	c := &Config{Root: root, Path: path}
	src := path
	if local != "" {
		var err error
		if data, err = overlay(data, path, top, local); err != nil {
			return nil, err
		}
		src = strings.TrimPrefix(path+" with "+local, " with ")
	}
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(c); err != nil && !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("%s: %w", src, err)
	}
	if err := c.complete(); err != nil {
		return nil, fmt.Errorf("%s: %w", src, err)
	}
	return c, nil
}

// overlay returns data, the configuration file at path, with the local
// configuration file at local, whose text is top, laid over it: a map is
// merged key by key, anything else in local replaces what data has.
func overlay(data []byte, path string, top []byte, local string) ([]byte, error) {
	var base, over yaml.Node
	if err := yaml.Unmarshal(data, &base); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if err := yaml.Unmarshal(top, &over); err != nil {
		return nil, fmt.Errorf("%s: %w", local, err)
	}
	if len(over.Content) == 0 {
		return data, nil
	}
	if len(base.Content) == 0 {
		return top, nil
	}
	return yaml.Marshal(merge(base.Content[0], over.Content[0]))
}

// read returns the configuration of the project at root as a file would
// hold it, the local file laid over the main one; nil when there is none
// or it cannot be read.
func read(root string) []byte {
	path := Find(root)
	data, err := os.ReadFile(path)
	if err != nil && path != "" {
		return nil
	}
	if local := FindLocal(root); local != "" {
		if top, err := os.ReadFile(local); err == nil {
			data, _ = overlay(data, path, top, local)
		}
	}
	return data
}

// merge lays over onto base and returns the result.
func merge(base, over *yaml.Node) *yaml.Node {
	if base.Kind != yaml.MappingNode || over.Kind != yaml.MappingNode {
		return over
	}
	for i := 0; i+1 < len(over.Content); i += 2 {
		k, v := over.Content[i], over.Content[i+1]
		j := 0
		for j < len(base.Content) && base.Content[j].Value != k.Value {
			j += 2
		}
		if j < len(base.Content) {
			base.Content[j+1] = merge(base.Content[j+1], v)
		} else {
			base.Content = append(base.Content, k, v)
		}
	}
	return base
}

// complete fills in the defaults and validates the result.
func (c *Config) complete() error {
	if c.Output == "" {
		c.Output = "_output"
	}
	var err error
	if c.Skip, err = NewIgnore(c.Ignore, c.Output); err != nil {
		return err
	}
	if err := c.Assets.resolve(); err != nil {
		return err
	}
	c.Skip.assets = c.Assets.dirs()
	if c.Vars == nil {
		c.Vars = map[string]string{}
	}
	if err := c.Web.complete("web", DefaultWeb); err != nil {
		return err
	}
	if err := c.Preview.complete("preview", DefaultPreview); err != nil {
		return err
	}
	if len(c.Formats) == 0 {
		c.Formats = Entries[Format]{
			{Name: "web", Value: Format{Type: StringList{TypeHTML}}},
		}
	}
	for i := range c.Formats {
		f := &c.Formats[i].Value
		f.Name = c.Formats[i].Name
		if len(f.Type) == 0 {
			f.Type = StringList{guessType(f.Name)}
		}
		for _, t := range f.Type {
			switch t {
			case TypeHTML, TypeDOCX, TypePDF:
			default:
				return fmt.Errorf("format %s: unknown type %q (want html, docx or pdf)", f.Name, t)
			}
		}
		if f.Has(TypeHTML) && len(f.Type) > 1 {
			return fmt.Errorf("format %s: html cannot be combined with another type", f.Name)
		}
		if len(f.CSS) > 0 && !f.IsWeb() {
			return fmt.Errorf("format %s: css applies to html formats only", f.Name)
		}
		if f.Subpages && !f.IsWeb() {
			return fmt.Errorf("format %s: subpages applies to html formats only", f.Name)
		}
		if f.Dir == "" {
			f.Dir = path.Join(c.Output, f.Name)
		}
	}
	if len(c.Audiences) == 0 {
		c.Audiences = Entries[Audience]{{Name: "all", Value: Audience{}}}
	}
	for i := range c.Audiences {
		a := &c.Audiences[i].Value
		a.Name = c.Audiences[i].Name
		if a.Title == "" {
			a.Title = a.Name
		}
	}
	if len(c.Topics) == 0 {
		folders, err := ContentFolders(c.Root, c.Skip)
		if err != nil {
			return err
		}
		for _, f := range folders {
			c.Topics = append(c.Topics, Entry[Topic]{Name: f})
		}
	}
	for i := range c.Topics {
		t := &c.Topics[i].Value
		t.Name = c.Topics[i].Name
		if t.Folder == "" {
			t.Folder = t.Name
		}
		t.Folder = filepath.ToSlash(filepath.Clean(t.Folder))
	}
	// Cross references must name something that exists.
	check := func(owner, axis string, names []string, known func(string) bool) error {
		for _, n := range names {
			if !known(n) {
				return fmt.Errorf("%s names unknown %s %q", owner, axis, n)
			}
		}
		return nil
	}
	isFormat := func(n string) bool { _, ok := c.Formats.Get(n); return ok }
	isAudience := func(n string) bool { _, ok := c.Audiences.Get(n); return ok }
	isTopic := func(n string) bool { _, ok := c.Topics.Get(n); return ok }
	for i := range c.Bundles {
		b := &c.Bundles[i].Value
		b.Name = c.Bundles[i].Name
		b.Title = cmp.Or(b.Title, b.Name)
		switch {
		case b.Name == AllTopics:
			return fmt.Errorf("bundle %s: %q stands for every topic; give the bundle another name", b.Name, AllTopics)
		case b.Name == "." || b.Name == ".." || strings.ContainsAny(b.Name, `/\`):
			return fmt.Errorf("bundle %s: the name goes into file names; it must not be . or .., nor hold / or \\", b.Name)
		case isTopic(b.Name):
			return fmt.Errorf("bundle %s: a topic has that name; give the bundle another name", b.Name)
		case len(b.Topics) == 0:
			return fmt.Errorf("bundle %s: no topics; list them as topics: [a, b]", b.Name)
		}
		for j, t := range b.Topics {
			if slices.Contains(b.Topics[:j], t) {
				return fmt.Errorf("bundle %s: topic %s is named twice", b.Name, t)
			}
		}
		owner := "bundle " + b.Name
		if err := check(owner, "topic", b.Topics, func(n string) bool { return n != AllTopics && isTopic(n) }); err != nil {
			return err
		}
		if err := check(owner, "format", b.Formats, isFormat); err != nil {
			return err
		}
		if err := check(owner, "audience", b.Audiences, isAudience); err != nil {
			return err
		}
	}
	isBundle := func(n string) bool { _, ok := c.Bundles.Get(n); return ok }
	for _, f := range c.Formats {
		if err := check("format "+f.Name, "topic", f.Value.Topics, func(n string) bool { return isTopic(n) || isBundle(n) }); err != nil {
			return err
		}
		if err := check("format "+f.Name, "audience", f.Value.Audiences, isAudience); err != nil {
			return err
		}
	}
	for _, d := range c.Publish {
		if err := d.Value.check(); err != nil {
			return fmt.Errorf("publish %s: %w", d.Name, err)
		}
		if err := check("publish "+d.Name, "format", d.Value.Formats, isFormat); err != nil {
			return err
		}
	}
	for _, t := range c.Topics {
		if err := check("topic "+t.Name, "format", t.Value.Formats, isFormat); err != nil {
			return err
		}
		if err := check("topic "+t.Name, "audience", t.Value.Audiences, isAudience); err != nil {
			return err
		}
	}
	// What the formats write is left out like the output folder is.
	for _, d := range c.OutputDirs()[1:] {
		if rel, err := filepath.Rel(c.Root, d); err == nil && filepath.IsLocal(rel) {
			c.Skip.addOutput(filepath.ToSlash(rel))
		}
	}
	return nil
}

// looseTree sets up a project without folio.yml that has no top-level
// topic folders: the whole tree is then one topic, named after the root
// folder, rendered to a website, a DOCX and a PDF.
func (c *Config) looseTree() error {
	folders, err := ContentFolders(c.Root, Ignore{outputs: []string{"_output"}})
	if err != nil {
		return err
	}
	if len(folders) > 0 {
		return nil
	}
	name := filepath.Base(c.Root)
	if name == AllTopics || strings.ContainsAny(name, `/\:`) {
		name = "docs"
	}
	c.Topics = Entries[Topic]{{Name: name, Value: Topic{Folder: "."}}}
	c.Formats = Entries[Format]{{Name: "web"}, {Name: TypeDOCX}, {Name: TypePDF}}
	return nil
}

func guessType(name string) string {
	switch strings.ToLower(name) {
	case "docx", "word", "handout", "handbook":
		return TypeDOCX
	case "pdf":
		return TypePDF
	}
	return TypeHTML
}

// ContentFolders lists the directories directly below root that hold
// content (a .qmd or .md file somewhere below them), in name order. What
// ig leaves out is invisible.
func ContentFolders(root string, ig Ignore) ([]string, error) {
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, e := range entries {
		n := e.Name()
		if !e.IsDir() || ig.Match(n, true) {
			continue
		}
		if hasContent(root, n, ig) {
			out = append(out, n)
		}
	}
	sort.Strings(out)
	return out, nil
}

// hasContent reports whether the folder rel below root holds a page that
// ig does not leave out.
func hasContent(root, rel string, ig Ignore) bool {
	found := false
	_ = filepath.WalkDir(filepath.Join(root, rel), func(p string, d os.DirEntry, err error) error {
		if err != nil || found {
			return filepath.SkipDir
		}
		n := d.Name()
		r, _ := filepath.Rel(root, p)
		if ig.Match(filepath.ToSlash(r), d.IsDir()) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if !d.IsDir() && IsContentFile(n) {
			found = true
			return filepath.SkipAll
		}
		return nil
	})
	return found
}

// IsContentFile reports whether a file name is a content page.
func IsContentFile(name string) bool {
	ext := strings.ToLower(filepath.Ext(name))
	return ext == ".qmd" || ext == ".md"
}

// Selection is one point of the matrix: what a single render produces.
type Selection struct {
	Config   *Config
	Topic    Topic
	Format   Format
	Audience Audience
	// Topics is the set of topics a website or a bundle covers. It is nil
	// for a topic's document, which covers Topic alone.
	Topics []Topic
	// Bundle is the bundle rendered, nil for none; Topic is then the
	// bundle's (see Bundle.topic), and Topics its volumes.
	Bundle *Bundle
	// Draft renders a draft (spec-render.yaml DRAFT): todos, comments,
	// reviews and new pages shown, and pages marked `draft: true` kept.
	Draft bool
}

// Vars returns the variables of the selection: the project's, then the
// topic's, the audience's and the format's (later ones win), and the
// built-ins topic, format, audience and today, the current date
// (YYYY-MM-DD).
func (s Selection) Vars() map[string]string {
	out := map[string]string{}
	for _, m := range []map[string]string{s.Config.Vars, s.Topic.Vars, s.Audience.Vars, s.Format.Vars} {
		for k, v := range m {
			out[k] = v
		}
	}
	out["topic"] = s.Topic.Name
	if s.Bundle != nil {
		out["bundle"] = s.Bundle.Name
	}
	out["format"] = s.Format.Name
	out["audience"] = s.Audience.Name
	out["today"] = time.Now().Format(time.DateOnly)
	if s.Config.Title != "" {
		if _, ok := out["title"]; !ok {
			out["title"] = s.Config.Title
		}
	}
	return out
}

// AudienceTemplate is the variable that names an audience's suffix on
// folder and file names, such as _DEV in chapter1_DEV.
const AudienceTemplate = "audience-template"

// Excludes reports whether a folder or file name (without extension)
// belongs to another audience: it ends, ignoring case, in another
// audience's audience-template and not in the selected one's.
func (s Selection) Excludes(name string) bool {
	name = strings.ToLower(name)
	ends := func(a Audience) bool {
		sel := s
		sel.Audience = a
		suffix := strings.ToLower(sel.Vars()[AudienceTemplate])
		return suffix != "" && strings.HasSuffix(name, suffix)
	}
	if ends(s.Audience) {
		return false
	}
	for _, a := range s.Config.Audiences {
		if a.Name != s.Audience.Name && ends(a.Value) {
			return true
		}
	}
	return false
}

// Keep decides whether content carrying the given classes survives this
// selection.
//
// A class is conditional when a format's show list names it (a format
// class, such as explanation), or when an audience's show list names it
// or it is an audience's name (an audience class, such as admin). Content
// with format classes is kept when the selected format shows one of them;
// content with audience classes is kept when the selected audience shows
// one of them. Both conditions apply to content that carries both kinds.
// Classes that are not conditional do not matter.
func (s Selection) Keep(classes []string) bool {
	var fmtCond, fmtShown, audCond, audShown bool
	for _, c := range classes {
		if s.Config.formatClass(c) {
			fmtCond = true
			fmtShown = fmtShown || slices.Contains(s.Format.Show, c)
		}
		if s.Config.audienceClass(c) {
			audCond = true
			audShown = audShown || c == s.Audience.Name || slices.Contains(s.Audience.Show, c)
		}
	}
	return (!fmtCond || fmtShown) && (!audCond || audShown)
}

func (c *Config) formatClass(class string) bool {
	for _, f := range c.Formats {
		if slices.Contains(f.Value.Show, class) {
			return true
		}
	}
	return false
}

func (c *Config) audienceClass(class string) bool {
	for _, a := range c.Audiences {
		if a.Name == class || slices.Contains(a.Value.Show, class) {
			return true
		}
	}
	return false
}

// Types lists what Quarto's `when-format` conditions compare against for
// this selection: the format's output types and its name.
func (s Selection) Types() []string {
	return append(append([]string(nil), s.Format.Type...), s.Format.Name)
}

// OutputDir is the absolute directory the selection writes into.
func (s Selection) OutputDir() (string, error) {
	dir, err := Interpolate(s.Format.Dir, s.Vars())
	if err != nil {
		return "", fmt.Errorf("format %s: dir: %w", s.Format.Name, err)
	}
	if s.Format.IsWeb() && len(s.Config.Audiences) > 1 && !strings.Contains(s.Format.Dir, "{") {
		// One site per audience: keep them apart unless the format says
		// where each goes.
		dir += "-" + s.Audience.Name
	}
	if s.Format.IsWeb() && s.Bundle != nil && !strings.Contains(s.Format.Dir, "{") {
		dir += "-" + s.Bundle.Name // beside the project's site
	}
	if dir = filepath.FromSlash(dir); !filepath.IsAbs(dir) {
		dir = filepath.Join(s.Config.Root, dir)
	}
	return filepath.Clean(dir), nil
}

// OutputDirs lists the absolute directories folio writes into: the
// output directory, then each selection's own (see Selection.OutputDir),
// without repeats.
func (c *Config) OutputDirs() []string {
	dirs := []string{filepath.Join(c.Root, filepath.FromSlash(c.Output))}
	sels, _ := c.Expand(Request{})
	for _, s := range sels {
		if d, err := s.OutputDir(); err == nil && !slices.Contains(dirs, d) {
			dirs = append(dirs, d)
		}
	}
	return dirs
}

// FileStem is the document's file name without extension.
func (s Selection) FileStem() (string, error) {
	pattern := s.Format.File
	if pattern == "" {
		pattern = "{topic}"
		if len(s.Config.Audiences) > 1 {
			pattern += "-{audience}"
		}
	}
	stem, err := Interpolate(pattern, s.Vars())
	if err != nil {
		return "", fmt.Errorf("format %s: file: %w", s.Format.Name, err)
	}
	return stem, nil
}

// Cover is the absolute path of the topic's cover image, or "".
func (s Selection) Cover() (string, error) {
	if s.Topic.Cover == "" {
		return "", nil
	}
	p, err := Interpolate(s.Topic.Cover, s.Vars())
	if err != nil {
		return "", fmt.Errorf("topic %s: cover: %w", s.Topic.Name, err)
	}
	return filepath.Join(s.Config.Root, filepath.FromSlash(p)), nil
}

// DefaultStrings are the texts folio puts into a render, by language and
// key, as folio ships them. English is the last resort for every
// language.
var DefaultStrings = map[string]map[string]string{
	"en": {"section_prefix": "Part", "chapter_prefix": "Chapter", "figure_prefix": "Figure"},
	"de": {"section_prefix": "Teil", "chapter_prefix": "Kapitel", "figure_prefix": "Abbildung"},
}

// FigureLabel returns the word before a figure's number, "Figure", ""
// unless the format numbers its figures.
func (s Selection) FigureLabel() string {
	if !s.Format.NumberedFigures {
		return ""
	}
	return Localize(s.Config.Strings, DefaultStrings, s.Config.Lang, "figure_prefix")
}

// Footer returns the selection's page footer, its placeholders not
// resolved: the format's, else the project's.
func (s Selection) Footer() string { return cmp.Or(s.Format.Footer, s.Config.Footer) }

// Prefixes returns what goes before the titles of the selection's sections
// and chapters, each "" unless the format asks for it.
func (s Selection) Prefixes() (section, chapter string) {
	own := s.Config.Strings
	if s.Format.SectionPrefix {
		section = Localize(own, DefaultStrings, s.Config.Lang, "section_prefix")
	}
	if s.Format.ChapterPrefix {
		chapter = Localize(own, DefaultStrings, s.Config.Lang, "chapter_prefix")
	}
	return section, chapter
}

// Localize returns the text of key in lang: the one own names, else the
// one defaults names, else the English one in either. Within either table
// a language tag falls back to its primary language, so "de-AT" finds
// "de", and the tables' languages match whatever their case.
func Localize(own, defaults map[string]map[string]string, lang, key string) string {
	lang = strings.ToLower(strings.ReplaceAll(lang, "_", "-"))
	primary, _, _ := strings.Cut(lang, "-")
	for _, table := range []map[string]map[string]string{own, defaults} {
		for _, l := range []string{lang, primary} {
			for k, texts := range table {
				if strings.EqualFold(k, l) && texts[key] != "" {
					return texts[key]
				}
			}
		}
	}
	for _, table := range []map[string]map[string]string{own, defaults} {
		if t := table["en"][key]; t != "" {
			return t
		}
	}
	return ""
}

// Template is the absolute path of the format's reference DOCX, or "".
func (s Selection) Template() (string, error) {
	if s.Format.Template == "" {
		return "", nil
	}
	p, err := Interpolate(s.Format.Template, s.Vars())
	if err != nil {
		return "", fmt.Errorf("format %s: template: %w", s.Format.Name, err)
	}
	return filepath.Join(s.Config.Root, filepath.FromSlash(p)), nil
}

// Stylesheets are the absolute paths of the format's extra stylesheets,
// and for a website of every topic the project's all.css, or else
// all.scss, in the project's StyleDir.
func (s Selection) Stylesheets() ([]string, error) {
	var out []string
	for _, c := range s.Format.CSS {
		p, err := Interpolate(c, s.Vars())
		if err != nil {
			return nil, fmt.Errorf("format %s: css: %w", s.Format.Name, err)
		}
		out = append(out, filepath.Join(s.Config.Root, filepath.FromSlash(p)))
	}
	if s.allTopics() {
		for _, name := range []string{"all.css", "all.scss"} {
			p := filepath.Join(s.Config.Root, filepath.FromSlash(s.Config.Assets.StyleDir()), name)
			if fi, err := os.Stat(p); err == nil && !fi.IsDir() {
				return append(out, p), nil
			}
		}
	}
	return out, nil
}

// allTopics reports whether the selection is a website of every topic.
func (s Selection) allTopics() bool {
	n := 0
	for _, t := range s.Config.Topics {
		if t.Name != AllTopics {
			n++
		}
	}
	return s.Topics != nil && len(s.Topics) == n
}

// String names the selection for logs.
func (s Selection) String() string {
	if s.Bundle != nil {
		return fmt.Sprintf("%s · %s · %s (bundle)", s.Bundle.Name, s.Format.Name, s.Audience.Name)
	}
	if s.Topics != nil {
		return fmt.Sprintf("%s · %s (site)", s.Format.Name, s.Audience.Name)
	}
	return fmt.Sprintf("%s · %s · %s", s.Topic.Name, s.Format.Name, s.Audience.Name)
}

var placeholder = regexp.MustCompile(`\{\{\s*([A-Za-z][\w.-]*)\s*\}\}|\{([A-Za-z][\w.-]*)\}`)

// Interpolate replaces {name} and {{name}} placeholders by their
// variables. A placeholder without a variable is an error, and is left
// empty in the text returned with it.
func Interpolate(s string, vars map[string]string) (string, error) {
	var missing []string
	out := placeholder.ReplaceAllStringFunc(s, func(m string) string {
		sub := placeholder.FindStringSubmatch(m)
		name := sub[1] + sub[2]
		v, ok := vars[name]
		if !ok {
			missing = append(missing, name)
			return ""
		}
		return v
	})
	if len(missing) > 0 {
		return out, fmt.Errorf("undefined variable %s in %q", strings.Join(missing, ", "), s)
	}
	return out, nil
}

// legacyConfig lists the project's old Quarto configuration files:
// `_quarto.yml` and the `_quarto-<axis>-<value>.yml` profiles.
func legacyConfig(root string) []string {
	var out []string
	for _, pattern := range []string{"_quarto.yml", "_quarto.yaml", "_quarto-*.yml", "_quarto-*.yaml"} {
		matches, _ := filepath.Glob(filepath.Join(root, pattern))
		for _, m := range matches {
			out = append(out, filepath.Base(m))
		}
	}
	return out
}
