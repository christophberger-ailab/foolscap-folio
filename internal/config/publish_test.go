package config

import (
	"slices"
	"strings"
	"testing"
)

// spec-publish.yaml CONFIG: the destinations keep their order, and what
// cannot be published to is an error in folio.yml.
func TestPublishDestinations(t *testing.T) {
	c, err := Load(project(t, `publish:
  MySite: {type: ssh, host: me@example.com, path: /var/www/docs, from: web}
  Share: {type: folder, path: ../share}
`))
	if err != nil {
		t.Fatal(err)
	}
	if got := c.Publish.Names(); !slices.Equal(got, []string{"MySite", "Share"}) {
		t.Errorf("destinations %q", got)
	}
	if d, _ := c.Publish.Get("MySite"); d != (Destination{Type: "ssh", Host: "me@example.com", Path: "/var/www/docs", From: "web"}) {
		t.Errorf("MySite %+v", d)
	}
	for yml, want := range map[string]string{
		"publish: {x: {path: /a}}":                           "type",
		"publish: {x: {type: ftp, path: /a}}":                "unknown type",
		"publish: {x: {type: folder}}":                       "path",
		"publish: {x: {type: folder, path: /a, host: h}}":    "host",
		"publish: {x: {type: ssh, path: /a}}":                "host",
		"publish: {x: {type: ssh, path: /a, host: -oX=y}}":   "host",
		"publish: {x: {type: ssh, path: /a, host: 'a b'}}":   "host",
		"publish: {x: {type: folder, path: /a, from: ../x}}": "from",
		"publish: {x: {type: folder, path: /a, from: /x}}":   "from",
	} {
		_, err := Load(project(t, yml))
		if err == nil || !strings.Contains(err.Error(), want) || !strings.Contains(err.Error(), "publish x") {
			t.Errorf("%s: err %v, want one about %s", yml, err, want)
		}
	}
}
