package site

import (
	"strings"
	"testing"
)

func TestSubpages(t *testing.T) {
	root, out := project(t)
	write(t, root, "dispatcher/index.qmd", "---\ntitle: Dispatcher\n---\n\n# Dispatcher\n\nBefore.\n\n"+
		"::: {.subpages title=\"Themen & mehr\"}\n:::\n\nAfter.\n")
	write(t, root, "dispatcher/a/deep.qmd", "---\ntitle: Deep\n---\n\nText.\n")
	write(t, root, "dispatcher/b.qmd", "---\ntitle: Page <B>\norder: 2\n---\n\n::: subpages\n:::\n\nA leaf.\n")
	write(t, root, "dispatcher/a/index.qmd", "---\ntitle: Page A\norder: 1\n---\n\n::: subpages\n:::\n")
	write(t, root, "index.md", "---\ntitle: Home\n---\n\n::: {.subpages}\n:::\n")
	if err := Build(opts(root, out)); err != nil {
		t.Fatal(err)
	}

	// A folder's index page lists its files and its folders with an index
	// page alike, in sidebar order, at the block's position.
	idx := read(t, out, "dispatcher/index.html")
	has(t, "index", idx,
		`<table class="subpages">`,
		"<thead><tr><th>Themen &amp; mehr</th></tr></thead>",
		`<tr><td><a href="a/index.html">Page A</a></td></tr>`,
		`<tr><td><a href="b.html">Page &lt;B&gt;</a></td></tr>`)
	// Not the pages further down, nor a folder without a page of its own.
	hasNot(t, "index", idx, `>Deep</a></td>`, `>Sub</a></td>`, `>Group</a></td>`)
	before, table, after := strings.Index(idx, "Before."), strings.Index(idx, "<table"), strings.Index(idx, "After.")
	if before > table || table > after {
		t.Errorf("table not at the block's position: %d %d %d", before, table, after)
	}
	if strings.Index(idx, ">Page A</a></td>") > strings.Index(idx, ">Page &lt;B&gt;</a></td>") {
		t.Error("subpages not in sidebar order")
	}

	// Without a title the table has no header; links are relative to the page.
	a := read(t, out, "dispatcher/a/index.html")
	has(t, "a", a, `<table class="subpages">`, `<tr><td><a href="deep.html">Deep</a></td></tr>`)
	hasNot(t, "a", a, "<thead>")

	// A page without subpages shows no table.
	hasNot(t, "b", read(t, out, "dispatcher/b.html"), "<table", "subpages")

	// The home page lists the topics.
	has(t, "home", read(t, out, "index.html"),
		`<tr><td><a href="dispatcher/index.html">Dispatcher</a></td></tr>`,
		`<tr><td><a href="x/index.html">Custom X</a></td></tr>`)
}

// A subpage without a title in its front matter is listed under its first
// heading, whatever its level, not under its file name.
func TestSubpagesHeadingTitle(t *testing.T) {
	root, out := project(t)
	write(t, root, "dispatcher/index.qmd", "---\ntitle: Dispatcher\n---\n\n::: subpages\n:::\n")
	write(t, root, "dispatcher/low-level.qmd", "Intro.\n\n## Second *level* `first` {#id .cls}\n\n# Later\n")
	write(t, root, "dispatcher/with-slides.qmd", "::: slide\n# On the slide\n:::\n\n```\n# code\n```\n\n### After & slide\n")
	write(t, root, "dispatcher/no-heading.qmd", "Just text.\n")
	if err := Build(opts(root, out)); err != nil {
		t.Fatal(err)
	}
	idx := read(t, out, "dispatcher/index.html")
	has(t, "index", idx,
		`<a href="low-level.html">Second level first</a>`,
		`<a href="with-slides.html">After &amp; slide</a>`,
		`<a href="no-heading.html">No heading</a>`)
	// The sidebar names the pages as the table does.
	has(t, "sidebar", idx, `>Second level first</a>`)
	hasNot(t, "index", idx, "Low level", "With slides", "On the slide")
}

// Issue #255: with Options.Subpages, every page with subpages ends in
// their table, unless a subpages block puts it elsewhere.
func TestAutoSubpages(t *testing.T) {
	root, out := project(t)
	write(t, root, "x/index.qmd", "---\ntitle: Xtopic\n---\n\nBefore.\n\n::: subpages\n:::\n\nAfter.\n")
	o := opts(root, out)
	o.Subpages = true
	if err := Build(o); err != nil {
		t.Fatal(err)
	}
	idx := read(t, out, "dispatcher/index.html")
	has(t, "index", idx, `<table class="subpages">`, `<tr><td><a href="a/index.html">Page A</a></td></tr>`)
	if strings.Index(idx, "Intro.") > strings.Index(idx, `<table class="subpages">`) {
		t.Error("table not at the end of the page")
	}
	// The block wins: one table, at its position.
	x := read(t, out, "x/index.html")
	if n := strings.Count(x, `<table class="subpages">`); n != 1 {
		t.Errorf("x has %d tables, want 1", n)
	}
	if strings.Index(x, "<table") > strings.Index(x, "After.") {
		t.Error("table not at the block's position")
	}
	// A page without subpages has none.
	hasNot(t, "x page", read(t, out, "x/page.html"), `<table class="subpages">`)

	// Without the option, no table is added.
	o.Subpages = false
	if err := Build(o); err != nil {
		t.Fatal(err)
	}
	hasNot(t, "index", read(t, out, "dispatcher/index.html"), `<table class="subpages">`)
}
