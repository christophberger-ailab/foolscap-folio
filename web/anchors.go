package web

import (
	"encoding/json"
	"net/http"

	"github.com/christophberger-ailab/foolscap-folio/internal/bookmaker"
	"github.com/christophberger-ailab/foolscap-folio/internal/build"
	"github.com/christophberger-ailab/foolscap-folio/internal/config"
	"github.com/christophberger-ailab/foolscap-folio/internal/markdown"
)

// anchor is one completion a cross-reference's key can take: Ref is what
// goes after the "#", Name the heading's text or the figure's caption,
// and Path the file of the page it is on, "" for the page being edited.
type anchor struct {
	Ref  string `json:"ref"`
	Name string `json:"name"`
	Path string `json:"path,omitempty"`
}

// anchors answers the editor's completion of `](#`: the headings and
// figures of the text the editor holds for the page at path, then those
// of the project's other pages (issue #186). A key the page's own
// reference would not reach unambiguously is qualified with its page.
func (s *server) anchors(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rel := r.FormValue("path")
	if _, err := s.resolvePath(rel); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	cfg, err := config.Load(s.root)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	fm, body, _ := bookmaker.ParseFrontMatter(r.FormValue("text"))
	page := pageKey(rel)
	doc := markdown.Parse([]byte(body))
	markdown.DropSlides(doc)
	markdown.AssignIDs(doc)
	local := markdown.Targets(doc, page, fm.PageID(), nil)
	var others []markdown.Target
	for _, t := range build.ProjectTargets(cfg, config.Format{}) {
		if t.Page != page && t.Key != "" {
			others = append(others, t)
		}
	}
	idx := markdown.NewIndex(local, others)
	out := []anchor{}
	for _, t := range local {
		if t.Key != "" {
			out = append(out, anchor{Ref: t.Key, Name: t.Name})
		}
	}
	for _, t := range others {
		ref := t.Key
		if got, n := idx.Lookup(ref, page); n != 1 || got.Page != t.Page {
			q := t.PageID
			if q == "" {
				q = t.Page
			}
			ref = q + ":" + ref
		}
		out = append(out, anchor{Ref: ref, Name: t.Name, Path: s.pageFile(t.Page)})
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(struct {
		Anchors []anchor `json:"anchors"`
	}{out})
}
