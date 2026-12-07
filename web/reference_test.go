package web

import (
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/christophberger-ailab/foolscap-folio/internal/config"
)

// fieldKeys lists the keys a file of type t may hold, as the struct tag
// named tag spells them, nested ones included. A field without the tag
// (such as an Entry's Value) is looked into without adding a key.
func fieldKeys(t reflect.Type, tag string, out map[string]bool) {
	switch t.Kind() {
	case reflect.Pointer, reflect.Slice, reflect.Array, reflect.Map:
		fieldKeys(t.Elem(), tag, out)
	case reflect.Struct:
		for i := range t.NumField() {
			f := t.Field(i)
			name, _, _ := strings.Cut(f.Tag.Get(tag), ",")
			if name == "-" || !f.IsExported() {
				continue
			}
			if name != "" {
				out[name] = true
			}
			fieldKeys(f.Type, tag, out)
		}
	}
}

// The references to folio.yml and config.cue name every key the files can
// hold, in every language of the help, so a new key cannot go undocumented.
func TestConfigReferencesNameEveryKey(t *testing.T) {
	for page, typ := range map[string]struct {
		t   reflect.Type
		tag string
	}{
		"folio-yml.md":  {reflect.TypeFor[config.Config](), "yaml"},
		"config-cue.md": {reflect.TypeFor[storedConfig](), "json"},
	} {
		keys := map[string]bool{}
		fieldKeys(typ.t, typ.tag, keys)
		for _, lang := range helpLanguages() {
			text, err := helpPage(lang.Code, page)
			if err != nil {
				t.Fatalf("%s/%s: %v", lang.Code, page, err)
			}
			for k := range keys {
				if !strings.Contains(string(text), "`"+k+"`") && !strings.Contains(string(text), k+":") {
					t.Errorf("%s/%s does not name the key %s", lang.Code, page, k)
				}
			}
		}
	}
}

// The references in docs/ are the English help pages, word for word, so
// the two cannot drift apart.
func TestConfigReferencesAreInDocs(t *testing.T) {
	for _, page := range []string{"folio-yml.md", "config-cue.md"} {
		docs, err := os.ReadFile("../docs/" + page)
		if err != nil {
			t.Fatal(err)
		}
		help, err := helpPage(helpFallback, page)
		if err != nil {
			t.Fatal(err)
		}
		if string(docs) != string(help) {
			t.Errorf("docs/%s differs from web/help/en/%s", page, page)
		}
	}
}

// Every field the app stores is one the schema allows: ticking Draft in
// the render pane must not make the settings unreadable.
func TestDraftSelectionIsStored(t *testing.T) {
	c := defaultConfig()
	c.Projects["/p"] = projectPrefs{Draft: true}
	b, err := renderConfig(c)
	if err != nil {
		t.Fatal(err)
	}
	got, err := decodeConfig(b, "config.cue")
	if err != nil {
		t.Fatal(err)
	}
	if !got.Projects["/p"].Draft {
		t.Error("draft was not read back")
	}
}
