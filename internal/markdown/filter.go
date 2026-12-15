package markdown

import (
	"fmt"
	"slices"
	"strings"

	"github.com/yuin/goldmark/ast"

	"github.com/christophberger-ailab/foolscap-folio/internal/config"
)

// Keep decides whether content carrying the given classes survives a
// render. Writers get it from the selection (config.Selection.Keep).
type Keep func(classes []string) bool

// alwaysDropped are classes no document or website output shows: the
// content of a slide deck and its speaker notes.
var alwaysDropped = map[string]bool{"slide": true, "notes": true}

// Filter removes every div and span that keep rejects, and unwraps the
// survivors that exist only to carry a condition. It runs before
// AssignIDs, so that only identifiers of surviving headings are counted.
func Filter(d *Document, keep Keep) { filter(d, keep, nil) }

func filter(d *Document, keep Keep, formats map[string]bool) { remove(d, dropper(keep, formats)) }

// dropper reports whether a div or span with attributes a is conditional
// content that an output of the given format types does not show.
func dropper(keep Keep, formats map[string]bool) func(Attrs) bool {
	return func(a Attrs) bool {
		return isSlide(a) || !quartoVisible(a, formats) || (keep != nil && !keep(a.Classes))
	}
}

// formatSet is the set of format names Quarto's conditions compare
// against, lower case; html includes html:js.
func formatSet(types []string) map[string]bool {
	formats := map[string]bool{}
	for _, t := range types {
		t = strings.ToLower(t)
		formats[t] = true
		if t == "html" {
			formats["html:js"] = true
		}
	}
	return formats
}

// DropSlides removes the slides and speaker notes, content no document
// or website shows, so that their headings and figures are neither
// numbered nor targets of a reference (issue #194).
func DropSlides(d *Document) { remove(d, isSlide) }

// isSlide reports whether a div or span with attributes a holds slide
// content or speaker notes.
func isSlide(a Attrs) bool {
	return slices.ContainsFunc(a.Classes, func(c string) bool { return alwaysDropped[c] })
}

// remove takes every div and span whose attributes drop selects out of d.
func remove(d *Document, drop func(Attrs) bool) {
	var gone []ast.Node
	_ = ast.Walk(d.Root, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		var a Attrs
		switch x := n.(type) {
		case *Div:
			a = x.Attrs
		case *Span:
			a = x.Attrs
		default:
			return ast.WalkContinue, nil
		}
		if drop(a) {
			gone = append(gone, n)
			return ast.WalkSkipChildren, nil
		}
		return ast.WalkContinue, nil
	})
	for _, n := range gone {
		if p := n.Parent(); p != nil {
			p.RemoveChild(p, n)
			prune(p, d.Source)
		}
	}
}

// prune removes a paragraph that dropped content left empty, and so the
// list item, the list or the quote that held nothing else, so that a
// list item that was all one span goes with it.
func prune(n ast.Node, src []byte) {
	for n != nil && n.Parent() != nil {
		switch n.Kind() {
		case ast.KindParagraph, ast.KindTextBlock, ast.KindListItem, ast.KindList, ast.KindBlockquote:
		default:
			return
		}
		for c := n.FirstChild(); c != nil; c = c.NextSibling() {
			if t, ok := c.(*ast.Text); !ok || strings.TrimSpace(string(t.Segment.Value(src))) != "" {
				return
			}
		}
		p := n.Parent()
		p.RemoveChild(p, n)
		n = p
	}
}

// quartoVisible reads Quarto's `.content-visible` / `.content-hidden`
// conditions on the output format: `when-format="html"` and
// `unless-format="docx"`. Profile and metadata conditions are not
// supported; such content is kept.
func quartoVisible(a Attrs, formats map[string]bool) bool {
	visible, hidden := a.Has("content-visible"), a.Has("content-hidden")
	if !visible && !hidden {
		return true
	}
	cond := true
	if f, ok := a.Get("when-format"); ok {
		cond = matchFormat(f, formats)
	} else if f, ok := a.Get("unless-format"); ok {
		cond = !matchFormat(f, formats)
	}
	if visible {
		return cond
	}
	return !cond
}

func matchFormat(f string, formatTypes map[string]bool) bool {
	for _, x := range strings.FieldsFunc(f, func(r rune) bool { return r == ',' || r == ' ' }) {
		if formatTypes[strings.ToLower(x)] {
			return true
		}
	}
	return false
}

// Options say how Prepare readies a document for one output.
type Options struct {
	// Keep decides the conditional content; nil keeps everything.
	Keep Keep
	// Formats are the output's types and format name (`html`, `docx`,
	// `handout`), which Quarto's `when-format` conditions compare against.
	Formats []string
	// Lang is the document language, for default callout titles.
	Lang string
	// CalloutTitles are the user's own callout titles per language and
	// type, which win over DefaultCalloutTitles (see CalloutTitles).
	CalloutTitles map[string]map[string]string
	// Demote is added to every heading level.
	Demote int
	// Draft makes todos and comments visible (see Todo and Comment).
	Draft bool
	// TodoMarks are what marks a todo; nil: DefaultTodoMarks.
	TodoMarks []string
	// NoDiagrams leaves Mermaid diagrams as code blocks, for a document
	// read only for its headings and figures.
	NoDiagrams bool
	// Warn, if set, receives the problems that do not stop the render,
	// such as a diagram that cannot be drawn.
	Warn func(format string, args ...any)
}

// Prepare readies a parsed document for a writer: conditional content
// removed, Mermaid diagrams drawn, headings demoted, callout titles
// settled and every heading given an identifier.
func (d *Document) Prepare(o Options) {
	filter(d, o.Keep, formatSet(o.Formats))
	if o.Draft {
		drafts(d, todoRegexp(o.TodoMarks))
	}
	if !o.NoDiagrams {
		drawDiagrams(d, o.Warn)
	}
	Demote(d, o.Demote)
	settleCallouts(d, CalloutTitles(o.CalloutTitles, o.Lang))
	AssignIDs(d)
}

// settleCallouts gives every callout its title attribute: the one it
// declares, else its first heading (removed from the body), else the
// type's title in titles.
func settleCallouts(d *Document, titles map[string]string) {
	_ = ast.Walk(d.Root, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		div, ok := n.(*Div)
		if !entering || !ok {
			return ast.WalkContinue, nil
		}
		c, ok := CalloutOf(div)
		if !ok {
			return ast.WalkContinue, nil
		}
		if _, has := div.Attrs.Get("title"); has {
			return ast.WalkContinue, nil
		}
		title := ""
		if h, ok := div.FirstChild().(*ast.Heading); ok {
			title = PlainText(h, d.Source)
			div.RemoveChild(div, h)
		}
		if title == "" && c.Type != "" {
			title = titles[c.Type]
		}
		if title != "" {
			div.Attrs.KV = append(div.Attrs.KV, [2]string{"title", title})
		}
		return ast.WalkContinue, nil
	})
}

// AssignIDs gives every heading an identifier: the one it declares, else
// one made from its text. Duplicates get -1, -2, … appended, as Pandoc
// does, so that the first heading keeps the identifier links point to.
func AssignIDs(d *Document) {
	seen := map[string]int{}
	_ = ast.Walk(d.Root, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		h, ok := n.(*ast.Heading)
		if !entering || !ok {
			return ast.WalkContinue, nil
		}
		a := AttrsOf(h)
		id := a.ID
		if id == "" {
			id = Slug(PlainText(h, d.Source))
			h.SetAttribute(autoIDKey, true)
		}
		if k, dup := seen[id]; dup {
			seen[id] = k + 1
			id = fmt.Sprintf("%s-%d", id, k+1)
			for seen[id] > 0 {
				id += "-1"
			}
		}
		seen[id]++
		a.ID = id
		setAttrs(h, a)
		h.SetAttributeString("id", id)
		return ast.WalkSkipChildren, nil
	})
}

// Demote adds delta to every heading level, capped at 6.
func Demote(d *Document, delta int) {
	if delta == 0 {
		return
	}
	_ = ast.Walk(d.Root, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if h, ok := n.(*ast.Heading); ok && entering {
			h.Level = min(max(h.Level+delta, 1), 6)
		}
		return ast.WalkContinue, nil
	})
}

// autoIDKey marks a heading whose identifier AssignIDs made from its text.
var autoIDKey = []byte("folio-auto-id")

// autoID reports whether a heading's identifier is one AssignIDs made
// from its text, or one the flattener generated for a page's title, rather
// than one its author wrote.
func autoID(h *ast.Heading) bool {
	_, ok := h.Attribute(autoIDKey)
	return ok || strings.HasPrefix(HeadingID(h), AnchorPrefix)
}

// HeadingID is the identifier AssignIDs gave a heading.
func HeadingID(h *ast.Heading) string { return AttrsOf(h).ID }

// IsPageBreak reports whether a div is the page break `{{< pagebreak >}}`
// turns into.
func IsPageBreak(d *Div) bool { return d.Attrs.Has("pagebreak") || d.Attrs.Has("folio-pagebreak") }

// SectionClass is the class of the div that holds a section's own page in
// a book, whose headings the renderers set in the section's fonts.
const SectionClass = "folio-section"

// VolumeClass is the class of the div that holds the index page of a
// bundle's volume: its title, which opens the volume, and its
// preliminaries.
const VolumeClass = "folio-volume"

// VolumeMark is the XML comment the DOCX writer puts before a volume's
// title, where the volume's cover goes.
const VolumeMark = "<!--" + VolumeClass + "-->"

// BookmarkClass is the class of the div a draft puts below the title of
// a bookmarked page, holding 🔖; the renderers set it in the top right
// corner of the page the title is on rather than in the text.
const BookmarkClass = "folio-bookmark"

// TOCClass is the class of the empty div that marks where a book's
// contents go: after its preliminaries.
const TOCClass = "folio-toc"

// Callout is a Quarto callout block.
type Callout struct {
	// Type is note, tip, warning, important or caution; "" for a plain
	// `.callout`.
	Type  string
	Title string
}

var calloutTypes = []string{"note", "tip", "warning", "important", "caution"}

// CalloutOf reports whether a div is a callout, and its title once
// Prepare has settled it.
func CalloutOf(d *Div) (Callout, bool) {
	var c Callout
	found := false
	for _, cl := range d.Attrs.Classes {
		if cl == "callout" {
			found = true
		}
		for _, t := range calloutTypes {
			if cl == "callout-"+t {
				c.Type, found = t, true
			}
		}
	}
	if !found {
		return c, false
	}
	c.Title, _ = d.Attrs.Get("title")
	return c, true
}

// DefaultCalloutTitles are the callout titles folio ships with, by
// language and type. English is the last resort for every language.
var DefaultCalloutTitles = map[string]map[string]string{
	"en": {"note": "Note", "tip": "Tip", "warning": "Warning", "important": "Important", "caution": "Caution"},
	"de": {"note": "Hinweis", "tip": "Tipp", "warning": "Warnung", "important": "Wichtig", "caution": "Vorsicht"},
}

// CalloutTitles returns the title of every callout type in lang: the one
// own names, else the one DefaultCalloutTitles names, else the English
// one. Within either table a language tag falls back to its primary
// language, so "de-AT" finds "de".
func CalloutTitles(own map[string]map[string]string, lang string) map[string]string {
	out := map[string]string{}
	for _, typ := range calloutTypes {
		out[typ] = config.Localize(own, DefaultCalloutTitles, lang, typ)
	}
	return out
}
