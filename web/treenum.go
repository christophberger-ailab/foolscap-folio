package web

import (
	"strconv"

	"github.com/christophberger-ailab/foolscap-folio/internal/build"
	"github.com/christophberger-ailab/foolscap-folio/internal/config"
	"github.com/christophberger-ailab/foolscap-folio/internal/project"
)

// numberTree gives the ordered pages of the tree the numbers their rows
// show. Where a format numbers headings (see numberingFormat), a page has
// the number of its title in the output, "Part 2", "Chapter 3" or "3.1"
// (issue #205); otherwise the sections are numbered 1., 2. within each
// topic, and the pages below them 1.1., 1.2. and so on. The home page and
// the topics carry no number. cfg may be nil.
func numberTree(pages []*project.Page, cfg *config.Config) {
	var f config.Format
	if cfg != nil {
		f = numberingFormat(cfg)
	}
	if !f.NumberedHeadings && !f.SectionPrefix && !f.ChapterPrefix {
		for _, topic := range pages {
			countPages(topic.Children, "")
		}
		return
	}
	numbers := map[string]string{}
	for _, t := range build.ProjectTargets(cfg, f) {
		if _, ok := numbers[t.Page]; !ok && !t.Figure {
			numbers[t.Page] = t.Number // the page's title comes first
		}
	}
	var set func([]*project.Page, int)
	set = func(pages []*project.Page, depth int) {
		for _, p := range pages {
			if depth > 0 && p.Order != nil {
				p.Number = numbers[pageKey(p.Path)]
			}
			set(p.Children, depth+1)
		}
	}
	set(pages, 0)
}

// countPages numbers the shown, ordered pages of a sibling group after
// prefix, and those below them after their own numbers.
func countPages(pages []*project.Page, prefix string) {
	n := 0
	for _, p := range pages {
		if p.Hidden {
			continue
		}
		if p.Order != nil {
			n++
			p.Number = prefix + strconv.Itoa(n) + "."
		}
		countPages(p.Children, prefix+strconv.Itoa(n)+".")
	}
}
