package config

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const bundleYML = `
formats:
  web: {type: html}
  pdf: {type: pdf}
audiences:
  std: {}
  admin: {}
topics:
  user: {}
  admin-guide: {folder: admin, audiences: [admin]}
  other: {}
bundles:
  superguide:
    title: Superguide
    subtitle: All you need to know
    topics: [user, admin-guide]
`

// A bundle renders its topics as one document per format and audience, and
// as one website, beside the topics' own renders (issue #273).
func TestBundleSelections(t *testing.T) {
	root := project(t, bundleYML, "user", "admin", "other")
	c, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}
	b, ok := c.Bundles.Get("superguide")
	if !ok || b.Name != "superguide" || b.Title != "Superguide" || b.Subtitle != "All you need to know" {
		t.Fatalf("bundle %+v", b)
	}
	sels, err := c.Expand(Request{Topics: []string{"superguide"}})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, s := range sels {
		if s.Bundle == nil || s.Bundle.Name != "superguide" || s.Topic.Name != "superguide" {
			t.Errorf("%s: bundle %v topic %q", s, s.Bundle, s.Topic.Name)
		}
		var names []string
		for _, t := range s.Topics {
			names = append(names, t.Name)
		}
		got = append(got, s.String()+" "+strings.Join(names, ","))
	}
	// The admin guide is for admins alone, so the std bundle leaves it out.
	want := []string{
		"superguide · web · std (bundle) user",
		"superguide · web · admin (bundle) user,admin-guide",
		"superguide · pdf · std (bundle) user",
		"superguide · pdf · admin (bundle) user,admin-guide",
	}
	if !slices.Equal(got, want) {
		t.Errorf("selections\n%q\nwant\n%q", got, want)
	}

	all, err := c.Expand(Request{})
	if err != nil {
		t.Fatal(err)
	}
	if n := len(all); n != 2+5+4 {
		t.Errorf("%d selections for everything, want 11", n)
	}
	topic, err := c.Expand(Request{Topics: []string{"user"}})
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range topic {
		if s.Bundle != nil {
			t.Errorf("a topic's request selects bundle %s", s)
		}
	}
}

func TestBundlePaths(t *testing.T) {
	root := project(t, bundleYML, "user", "admin", "other")
	c, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}
	sels, err := c.Expand(Request{Topics: []string{"superguide"}, Audiences: []string{"std"}})
	if err != nil {
		t.Fatal(err)
	}
	web, pdf := sels[0], sels[1]
	if v := pdf.Vars(); v["topic"] != "superguide" || v["bundle"] != "superguide" {
		t.Errorf("vars %v", v)
	}
	if stem, _ := pdf.FileStem(); stem != "superguide-std" {
		t.Errorf("file stem %q", stem)
	}
	if dir, _ := pdf.OutputDir(); dir != filepath.Join(root, "_output", "pdf") {
		t.Errorf("pdf dir %s", dir)
	}
	// A bundle's website is a site of its own, beside the project's.
	if dir, _ := web.OutputDir(); dir != filepath.Join(root, "_output", "web-std-superguide") {
		t.Errorf("web dir %s", dir)
	}
	if !slices.Contains(c.OutputDirs(), filepath.Join(root, "_output", "web-std-superguide")) {
		t.Errorf("output dirs %q", c.OutputDirs())
	}
}

func TestBundleErrors(t *testing.T) {
	for yml, want := range map[string]string{
		"bundles: {b: {topics: [nope]}}":                    `bundle b names unknown topic "nope"`,
		"bundles: {b: {}}":                                  "bundle b: no topics",
		"bundles: {b: {topics: [all]}}":                     `bundle b names unknown topic "all"`,
		"bundles: {user: {topics: [user]}}":                 `bundle user: a topic has that name`,
		"bundles: {all: {topics: [user]}}":                  `bundle all: "all" stands for every topic`,
		"bundles: {b: {topics: [user, user]}}":              `bundle b: topic user is named twice`,
		"bundles: {b: {topics: [user], formats: [nope]}}":   `bundle b names unknown format "nope"`,
		"bundles: {b: {topics: [user], audiences: [nope]}}": `bundle b names unknown audience "nope"`,
		"bundles: {../up: {topics: [user]}}":                `bundle ../up: the name goes into file names`,
		"bundles: {'a\\b': {topics: [user]}}":               `the name goes into file names`,
		"bundles: {..: {topics: [user]}}":                   `bundle ..: the name goes into file names`,
	} {
		root := project(t, yml, "user")
		if _, err := Load(root); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: err %v, want %q", yml, err, want)
		}
	}
}

// A bundle takes part in the formats and audiences it names, and a format
// that lists its topics in those that name the bundle.
func TestBundleRestrictions(t *testing.T) {
	root := project(t, `
formats:
  web: {type: html, topics: [user]}
  pdf: {type: pdf}
  docx: {type: docx, topics: [user, b]}
bundles:
  b: {topics: [user, other], formats: [pdf, docx, web]}
`, "user", "other")
	c, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}
	sels, err := c.Expand(Request{Topics: []string{"b"}})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, s := range sels {
		got = append(got, s.Format.Name)
	}
	if want := []string{"pdf", "docx"}; !slices.Equal(got, want) {
		t.Errorf("formats %q, want %q", got, want)
	}
	if b, _ := c.Bundles.Get("b"); b.Title != "b" {
		t.Errorf("default title %q", b.Title)
	}
}
