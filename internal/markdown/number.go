package markdown

import (
	"fmt"
	"slices"
	"strings"

	"github.com/yuin/goldmark/ast"
)

// Numbering says how NumberHeadings numbers a book.
type Numbering struct {
	// SectionPrefixed and ChapterPrefixed say that a prefix numbers the
	// sections' or the chapters' titles already.
	SectionPrefixed, ChapterPrefixed bool
	// PerPart numbers the chapters within each section, after its number:
	// "2.1", "2.1.3" (issue #207).
	PerPart bool
}

// NumberHeadings puts numbers before the headings of a book, as "1.2 ":
// its chapters are numbered through the book, as the chapter prefix counts
// them, or within each section with n.PerPart, and their headings below
// them. The headings below a section's title count as its chapters, one
// level up. The preliminaries before the contents marker, the sections'
// titles and the headings with the class `unnumbered` get no number. A book
// without chapters numbers its sections instead. A title whose prefix
// numbers it already, as n says, keeps it alone. Each volume of a bundle
// is numbered as a book of its own; its index page gets no number.
func NumberHeadings(d *Document, n Numbering) {
	type heading struct {
		h               *ast.Heading
		section, volume bool
	}
	var hs []heading
	chapters := false
	marker := TOCMarker(d.Root)
	listing := marker == nil
	_ = ast.Walk(d.Root, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		if n == marker {
			listing = true
		}
		if h, ok := n.(*ast.Heading); ok {
			if listing {
				s, v := InSection(h), InVolume(h)
				chapters = chapters || h.Level == 1 && !s && !v
				hs = append(hs, heading{h, s, v})
			}
			return ast.WalkSkipChildren, nil
		}
		return ast.WalkContinue, nil
	})
	prefixed := n.ChapterPrefixed
	if !chapters {
		prefixed = n.SectionPrefixed
	}
	perPart := n.PerPart && chapters
	var count [6]int
	part := 0
	for _, x := range hs {
		level := x.h.Level
		if x.volume {
			if level <= 1 {
				part = 0
				clear(count[:])
			}
			continue
		}
		if x.section && chapters {
			if level <= 1 {
				if perPart {
					part++
					clear(count[:])
				}
				continue
			}
			level-- // the headings below a section's title are chapters (issue #246)
		}
		if AttrsOf(x.h).Has("unnumbered") {
			continue
		}
		level = min(max(level, 1), 6)
		count[level-1]++
		clear(count[level:])
		if level == 1 && prefixed {
			continue
		}
		var num []string
		if perPart {
			num = append(num, fmt.Sprint(part))
		}
		for _, c := range count[:level] {
			num = append(num, fmt.Sprint(c))
		}
		SetHeadingNumber(x.h, strings.Join(num, "."))
	}
}

var numberKey = []byte("folio-number")

// SetHeadingNumber puts num, as "1.2", before a heading's text.
func SetHeadingNumber(h *ast.Heading, num string) {
	h.InsertBefore(h, h.FirstChild(), ast.NewString([]byte(num+" ")))
	h.SetAttribute(numberKey, num)
}

// HeadingNumber is the number SetHeadingNumber put before a heading, or
// the prefix that numbers a section's or chapter's title ("Chapter 3"),
// "" for neither.
func HeadingNumber(h *ast.Heading) string {
	if p, ok := AttrsOf(h).Get(PrefixAttr); ok {
		return strings.TrimRight(strings.TrimSpace(p), ":")
	}
	if v, ok := h.Attribute(numberKey); ok {
		return v.(string)
	}
	return ""
}

// HeadingPrefix is the prefix before a section's or chapter's title,
// "Chapter 3: ", "" for none.
func HeadingPrefix(h *ast.Heading) string {
	p, _ := AttrsOf(h).Get(PrefixAttr)
	return p
}

// SetHeadingPrefix puts prefix, as "Chapter 3: ", before a heading's text,
// as the flattener puts it before a chapter's title.
func SetHeadingPrefix(h *ast.Heading, prefix string) {
	h.InsertBefore(h, h.FirstChild(), ast.NewString([]byte(prefix)))
	a := AttrsOf(h)
	a.KV = append(slices.Clone(a.KV), [2]string{PrefixAttr, prefix})
	setAttrs(h, a)
}

// HeadingName is a heading's text without its number and prefix.
func HeadingName(h *ast.Heading, src []byte) string {
	s := strings.TrimSpace(PlainText(h, src))
	if v, ok := h.Attribute(numberKey); ok {
		s = strings.TrimPrefix(s, v.(string)+" ")
	}
	if p, ok := AttrsOf(h).Get(PrefixAttr); ok {
		s = strings.TrimPrefix(s, p)
	}
	return strings.TrimSpace(s)
}

// PrefixAttr is the heading attribute that holds the prefix the
// flattener put before a section's or chapter's title, "Chapter 3: ".
const PrefixAttr = "folio-prefix"

// NumberFigures labels the figures of a document "<label> 1", "<label> 2"
// and so on through the document (see FigureLabel); the caption shows the
// label before the alt text.
func NumberFigures(d *Document, label string) {
	for i, img := range Figures(d) {
		SetFigureLabel(img, fmt.Sprintf("%s %d", label, i+1))
	}
}

// Figures lists the images of a document that have a caption, in document
// order, leaving out those in table cells and footnotes, which show none.
func Figures(d *Document) []*ast.Image {
	var out []*ast.Image
	_ = ast.Walk(d.Root, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		switch n.Kind().String() {
		case "TableCell", "Footnote":
			return ast.WalkSkipChildren, nil
		}
		if _, ok := FigureCaption(n, d.Source); ok {
			out = append(out, figureImage(n, d.Source))
			return ast.WalkSkipChildren, nil
		}
		return ast.WalkContinue, nil
	})
	return out
}

var figureKey = []byte("folio-figure")

// SetFigureLabel gives a figure's image its label, as "Figure 3".
func SetFigureLabel(img *ast.Image, label string) { img.SetAttribute(figureKey, label) }

// FigureLabel is the label SetFigureLabel gave an image, "" for none.
func FigureLabel(img ast.Node) string {
	if v, ok := img.Attribute(figureKey); ok {
		return v.(string)
	}
	return ""
}

// TOCMarker returns the div that marks where a book's contents go, or nil.
func TOCMarker(root ast.Node) ast.Node {
	var marker ast.Node
	_ = ast.Walk(root, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if d, ok := n.(*Div); ok && entering && d.Attrs.Has(TOCClass) {
			marker = d
			return ast.WalkStop, nil
		}
		return ast.WalkContinue, nil
	})
	return marker
}

// InSection reports whether n is part of a section's own page.
func InSection(n ast.Node) bool { return in(n, SectionClass) }

// InVolume reports whether n is part of a volume's index page.
func InVolume(n ast.Node) bool { return in(n, VolumeClass) }

// in reports whether n is inside a div of the class.
func in(n ast.Node, class string) bool {
	for p := n.Parent(); p != nil; p = p.Parent() {
		if d, ok := p.(*Div); ok && d.Attrs.Has(class) {
			return true
		}
	}
	return false
}
