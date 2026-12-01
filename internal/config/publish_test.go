package config

import (
	"reflect"
	"slices"
	"strings"
	"testing"
)

// spec-publish.yaml CONFIG: the destinations keep their order, and what
// cannot be published to is an error in folio.yml.
func TestPublishDestinations(t *testing.T) {
	c, err := Load(project(t, `formats: {web: {type: html}, pdf: {type: pdf}}
publish:
  MySite: {type: ssh, host: me@example.com, path: /var/www/docs, formats: [web]}
  Share: {type: folder, path: ../share}
`))
	if err != nil {
		t.Fatal(err)
	}
	if got := c.Publish.Names(); !slices.Equal(got, []string{"MySite", "Share"}) {
		t.Errorf("destinations %q", got)
	}
	if d, _ := c.Publish.Get("MySite"); !reflect.DeepEqual(d, Destination{Type: "ssh", Host: "me@example.com", Path: "/var/www/docs", Formats: []string{"web"}}) {
		t.Errorf("MySite %+v", d)
	}
	for yml, want := range map[string]string{
		"publish: {x: {path: /a}}":                                "type",
		"publish: {x: {type: ftp, path: /a}}":                     "unknown type",
		"publish: {x: {type: folder}}":                            "path",
		"publish: {x: {type: folder, path: /a, host: h}}":         "host",
		"publish: {x: {type: ssh, path: /a}}":                     "host",
		"publish: {x: {type: ssh, path: /a, host: -oX=y}}":        "host",
		"publish: {x: {type: ssh, path: /a, host: 'a b'}}":        "host",
		"publish: {x: {type: folder, path: /a, formats: [nope]}}": "format",
	} {
		_, err := Load(project(t, yml))
		if err == nil || !strings.Contains(err.Error(), want) || !strings.Contains(err.Error(), "publish x") {
			t.Errorf("%s: err %v, want one about %s", yml, err, want)
		}
	}
}
