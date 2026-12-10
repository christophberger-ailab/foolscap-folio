package web

import (
	"net/http"

	"github.com/christophberger-ailab/foolscap-folio/lint"
)

// lintConfig is the lint section of config.cue. Interval is a pointer so
// that a file written before the section existed gets the default rather
// than 0, which turns the polling off.
type lintConfig struct {
	Interval *int `json:"interval"`
}

const defaultLintInterval = 10

// every is how many seconds the Lint pane waits between two runs; 0 for
// none.
func (l lintConfig) every() int {
	if l.Interval == nil {
		return defaultLintInterval
	}
	return *l.Interval
}

// lintHandler answers with the Lint pane's list: what `folio lint` finds
// in the whole project (issue #252).
func (s *server) lintHandler(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	root := s.root
	s.mu.Unlock()
	if root == "" {
		http.Error(w, "no project open", http.StatusBadRequest)
		return
	}
	rep, err := lint.Check(root, "", "")
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	s.render(w, "lint-list", rep)
}
