package markdown

import (
	"slices"
	"testing"

	"github.com/yuin/goldmark/ast"
)

func headingTexts(d *Document) []string {
	var out []string
	_ = ast.Walk(d.Root, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if h, ok := n.(*ast.Heading); ok && entering {
			out = append(out, PlainText(h, d.Source))
			return ast.WalkSkipChildren, nil
		}
		return ast.WalkContinue, nil
	})
	return out
}

func numbered(md string, sectionPrefixed, chapterPrefixed bool) []string {
	return numberedAs(md, Numbering{SectionPrefixed: sectionPrefixed, ChapterPrefixed: chapterPrefixed})
}

func numberedAs(md string, n Numbering) []string {
	d := Parse([]byte(md))
	d.Prepare(Options{})
	NumberHeadings(d, n)
	return headingTexts(d)
}

const numberBook = "# Book {.unnumbered}\n\n## Foreword\n\n::: folio-toc\n:::\n\n" +
	":::: folio-section\n# Part One\n\n## Intro\n::::\n\n# Pages\n\n## Front matter\n\n### Fields\n\n## Callouts {-}\n\n## Levels\n\n" +
	":::: folio-section\n# Part Two\n::::\n\n# Images\n\n## Paths\n"

// Chapters are numbered through the book and their headings below them;
// the preliminaries, the sections and unnumbered headings are not
// (issue #124).
func TestNumberHeadings(t *testing.T) {
	want := []string{"Book", "Foreword", "Part One", "1 Intro", "2 Pages", "2.1 Front matter", "2.1.1 Fields",
		"Callouts", "2.2 Levels", "Part Two", "3 Images", "3.1 Paths"}
	if got := numbered(numberBook, false, false); !slices.Equal(got, want) {
		t.Errorf("got  %q\nwant %q", got, want)
	}
	// A chapter prefix numbers the chapter's title already.
	want[3], want[4], want[10] = "Intro", "Pages", "Images"
	if got := numbered(numberBook, true, true); !slices.Equal(got, want) {
		t.Errorf("with prefixes:\ngot  %q\nwant %q", got, want)
	}
}

// With chapters per part, the chapters start at 1 in each section and
// carry the section's number before theirs (issue #207).
func TestNumberHeadingsPerPart(t *testing.T) {
	want := []string{"Book", "Foreword", "Part One", "1.1 Intro", "1.2 Pages", "1.2.1 Front matter", "1.2.1.1 Fields",
		"Callouts", "1.2.2 Levels", "Part Two", "2.1 Images", "2.1.1 Paths"}
	if got := numberedAs(numberBook, Numbering{PerPart: true}); !slices.Equal(got, want) {
		t.Errorf("got  %q\nwant %q", got, want)
	}
	want[3], want[4], want[10] = "Intro", "Pages", "Images"
	if got := numberedAs(numberBook, Numbering{ChapterPrefixed: true, PerPart: true}); !slices.Equal(got, want) {
		t.Errorf("with a chapter prefix:\ngot  %q\nwant %q", got, want)
	}
	// A book without chapters has no parts to number them in.
	md := ":::: folio-section\n# First\n\n## Setup\n::::\n"
	if got, want := numberedAs(md, Numbering{PerPart: true}), []string{"1 First", "1.1 Setup"}; !slices.Equal(got, want) {
		t.Errorf("sections: got %q, want %q", got, want)
	}
}

// In a book with chapters, the headings below a section's title are its
// chapters, numbered with the chapters of the section's pages (issue #246).
func TestNumberHeadingsInSections(t *testing.T) {
	md := ":::: folio-section\n# Part 1\n\n## Inline\n\n### Detail\n\n## Notes {-}\n::::\n\n# Page\n\n## Sub\n"
	want := []string{"Part 1", "1.1 Inline", "1.1.1 Detail", "Notes", "1.2 Page", "1.2.1 Sub"}
	if got := numberedAs(md, Numbering{PerPart: true}); !slices.Equal(got, want) {
		t.Errorf("got  %q\nwant %q", got, want)
	}
}

// A book without chapters numbers its sections instead.
func TestNumberHeadingsOfSections(t *testing.T) {
	md := ":::: folio-section\n# First\n\n## Setup\n::::\n\n:::: folio-section\n# Second\n\n## Use\n::::\n"
	if got, want := numbered(md, false, false), []string{"1 First", "1.1 Setup", "2 Second", "2.1 Use"}; !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
	if got, want := numbered(md, true, false), []string{"First", "1.1 Setup", "Second", "2.1 Use"}; !slices.Equal(got, want) {
		t.Errorf("with a section prefix: got %q, want %q", got, want)
	}
	// Without a book's structure, every heading counts.
	if got, want := numbered("# A\n\n## B\n\n# C\n", false, false), []string{"1 A", "1.1 B", "2 C"}; !slices.Equal(got, want) {
		t.Errorf("plain: got %q, want %q", got, want)
	}
}

// Each volume of a bundle is numbered as its own book; its title and its
// preliminaries are not numbered (issue #273).
func TestNumberHeadingsInVolumes(t *testing.T) {
	md := "# Bundle {.unnumbered}\n\n::: folio-toc\n:::\n\n" +
		":::: folio-volume\n# User {.unnumbered}\n\n## Welcome\n::::\n\n:::: folio-section\n# Basics\n::::\n\n# Start\n\n## Install\n\n" +
		":::: folio-volume\n# Admin {.unnumbered}\n::::\n\n# Setup\n\n## Users\n"
	want := []string{"Bundle", "User", "Welcome", "Basics", "1 Start", "1.1 Install", "Admin", "1 Setup", "1.1 Users"}
	if got := numberedAs(md, Numbering{}); !slices.Equal(got, want) {
		t.Errorf("got  %q\nwant %q", got, want)
	}
	want[4], want[5], want[7], want[8] = "1.1 Start", "1.1.1 Install", "0.1 Setup", "0.1.1 Users"
	if got := numberedAs(md, Numbering{PerPart: true}); !slices.Equal(got, want) {
		t.Errorf("per part:\ngot  %q\nwant %q", got, want)
	}
}
