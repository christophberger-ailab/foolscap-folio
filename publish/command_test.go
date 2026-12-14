package publish

import (
	"bytes"
	"slices"
	"strings"
	"testing"

	"github.com/christophberger-ailab/foolscap-folio/internal/config"
)

// COMMAND 7: with nothing rendered for a destination, publish asks on the
// terminal whether to render, and what.
func TestOfferRender(t *testing.T) {
	cfg := project(t, "")
	for _, c := range []struct {
		name, in string
		ok       bool
		want     config.Request
	}{
		{"defaults", "\n\n\n\n\n", true, config.Request{Formats: []string{"docx"}}},
		{"chosen", "y\npdf, docx\nguide\nstd\ny\n", true, config.Request{Formats: []string{"pdf", "docx"}, Topics: []string{"guide"}, Audiences: []string{"std"}, Draft: true}},
		{"declined", "n\n", false, config.Request{}},
		{"closed", "", false, config.Request{}},
	} {
		var out bytes.Buffer
		req, ok, err := offerRender(strings.NewReader(c.in), &out, cfg, []string{"docs"}, []string{"docx"})
		if err != nil || ok != c.ok || !slices.Equal(req.Formats, c.want.Formats) || !slices.Equal(req.Topics, c.want.Topics) || !slices.Equal(req.Audiences, c.want.Audiences) || req.Draft != c.want.Draft {
			t.Errorf("%s: got %+v %v %v\n%s", c.name, req, ok, err, &out)
		}
		if !strings.Contains(out.String(), "Nothing is rendered yet for docs") {
			t.Errorf("%s: no word on what lacks a render:\n%s", c.name, &out)
		}
	}
	var out bytes.Buffer
	if _, _, err := offerRender(strings.NewReader("y\nnope\n\n\n\n"), &out, cfg, []string{"docs"}, []string{"docx"}); err == nil || !strings.Contains(err.Error(), "nope") {
		t.Errorf("unknown format: err %v", err)
	}
	if !strings.Contains(out.String(), "web, pdf, docx") || !strings.Contains(out.String(), "guide") {
		t.Errorf("the questions do not list the choices:\n%s", &out)
	}
}
