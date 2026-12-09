package bookmaker

import (
	"fmt"
	"strings"

	"github.com/christophberger-ailab/foolscap-folio/internal/foliocore"
)

// strayMark is what a draft puts above a stray h1.
const strayMark = "::: {.callout-warning .folio-review title=\"\"}\n" +
	"**Stray h1:** a page has one h1, its first heading. Make this one h2 or lower.\n:::"

// strayH1s returns the h1 headings that are not the page's title (issue
// #250). A page has one h1, its first heading; a content div
// (`::: explanation`, `::: tutorial`) may repeat it, since a render keeps
// one of them, but no h1 may follow another heading that a render shows
// with it, and none may say something else. Headings in asides do not
// count: they are not the page's headings.
func strayH1s(hs []heading) []heading {
	var (
		out   []heading
		title string
		seen  = map[int]bool{} // blocks that have a heading; 0 is outside any div
	)
	for _, h := range hs {
		if h.Aside {
			continue
		}
		if h.Level == 1 {
			text := normaliseTitle(h.Text())
			shownAfter := seen[h.Block] || seen[0] || h.Block == 0 && len(seen) > 0
			switch {
			case shownAfter || title != "" && text != title:
				out = append(out, h)
			case title == "":
				title = text
			}
		}
		seen[h.Block] = true
	}
	return out
}

// StrayH1s returns the numbers of the lines of src, a page with its front
// matter, that hold a stray h1 heading (see strayH1s).
func StrayH1s(src string) []int {
	_, body, _ := foliocore.SplitFrontMatter(src)
	offset := strings.Count(src, "\n") - strings.Count(body, "\n")
	var out []int
	for _, h := range strayH1s(findHeadings(strings.Split(body, "\n"))) {
		out = append(out, offset+h.Index+1)
	}
	return out
}

// markStrayH1s warns about the stray h1 headings of n's page and, in a
// draft, puts strayMark above each. The mark shares the heading's line, so
// the line indices of the headings stay what they were.
func markStrayH1s(lines []string, headings []heading, n *Node, opts Options, res *Result) {
	for _, h := range strayH1s(headings) {
		res.Warnings = append(res.Warnings, fmt.Sprintf(
			"%s: stray h1 heading %q: a page has one h1, its first heading; make this one h2 or lower",
			n.Page.Rel, h.Text()))
		if opts.Draft {
			lines[h.Index] = strayMark + "\n\n" + lines[h.Index]
		}
	}
}
