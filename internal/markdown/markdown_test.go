package markdown

import (
	"strings"
	"testing"
)

func render(t *testing.T, src string, o Options) string {
	t.Helper()
	d := Parse([]byte(src))
	d.Prepare(o)
	out, err := HTML(d)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestDivsNest(t *testing.T) {
	src := ":::: outer\n::: {.inner #x}\nText\n:::\n\nAfter\n::::\n\nOutside\n"
	got := render(t, src, Options{})
	want := "<div class=\"outer\">\n<div id=\"x\" class=\"inner\">\n<p>Text</p>\n</div>\n<p>After</p>\n</div>\n<p>Outside</p>\n"
	if got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

func TestDivSameFenceWidthNests(t *testing.T) {
	src := "::: a\n::: b\nx\n:::\ny\n:::\nz\n"
	got := render(t, src, Options{})
	if !strings.Contains(got, "<div class=\"a\">\n<div class=\"b\">\n<p>x</p>\n</div>\n<p>y</p>\n</div>\n<p>z</p>") {
		t.Errorf("got\n%s", got)
	}
}

func TestFenceInCodeDoesNotCloseDiv(t *testing.T) {
	src := "::: a\n```\n:::\n```\nafter\n:::\n"
	got := render(t, src, Options{})
	if !strings.Contains(got, "<code>:::\n</code>") || !strings.Contains(got, "<p>after</p>\n</div>") {
		t.Errorf("got\n%s", got)
	}
}

// Issue #163: an HTML comment is read before the divs around it, so a
// fence in it, a whole callout even, does not close the div the comment
// is in, which would leave the comment open and the rest of the page
// unseen.
func TestFenceInCommentDoesNotCloseDiv(t *testing.T) {
	src := "::: {.pol}\nIn.\n\n<!--\n\n:::: {.callout-caution}\nWarn\n\n::::\n\nNote\n-->\n\nStill in.\n:::\n\nAfter\n"
	got := render(t, src, Options{})
	want := "<div class=\"pol\">\n<p>In.</p>\n<!--\n\n:::: {.callout-caution}\nWarn\n\n::::\n\nNote\n-->\n<p>Still in.</p>\n</div>\n<p>After</p>\n"
	if got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

// Issue #175: an HTML block that ends on its first line, a one-line
// comment for one, is over before the next line, so a closing fence right
// after it closes the div it is in, and the rest of the page is not
// swallowed by a div that never closes, nor dropped with its speaker notes.
func TestFenceAfterOneLineCommentClosesDiv(t *testing.T) {
	src := "::: a\n<!-- note -->\n:::\n\nAfter\n"
	want := "<div class=\"a\">\n<!-- note -->\n</div>\n<p>After</p>\n"
	if got := render(t, src, Options{}); got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
	src = "::: slide\n\nShown on slides.\n\n:::: {.notes}\n<!-- Speaker notes go here -->\n::::\n\n:::\n\n::: explanation\nMore text\n:::\n"
	want = "<div class=\"explanation\">\n<p>More text</p>\n</div>\n"
	if got := render(t, src, Options{}); got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
	src = "::: a\n<script>x()</script>\n:::\n\nAfter\n"
	if got := render(t, src, Options{}); !strings.Contains(got, "</script>\n</div>\n<p>After</p>") {
		t.Errorf("got\n%s", got)
	}
}

// Issue #163: a span that holds a whole line, its list marker included,
// is read before the list, so that the item is the audience's: a list
// item where the span is kept, and nothing where it is not.
func TestSpanHoldsAListItem(t *testing.T) {
	src := "- Item 1\n- Item 2\n[- Item 3 is only for POL]{.pol}\n- Item 4\n\n[> Only POL]{.pol}\n\n[Only POL]{.pol}\n\n```\n[- code]{.pol}\n```\n"
	pol := render(t, src, Options{Keep: func(c []string) bool { return true }})
	for _, w := range []string{"<li>Item 2</li>\n<li><span class=\"pol\">Item 3 is only for POL</span></li>\n<li>Item 4</li>", "<blockquote>\n<p><span class=\"pol\">Only POL</span></p>\n</blockquote>", "<code>[- code]{.pol}\n</code>"} {
		if !strings.Contains(pol, w) {
			t.Errorf("pol: missing %q in\n%s", w, pol)
		}
	}
	std := render(t, src, Options{Keep: func(c []string) bool { return len(c) == 0 || c[0] != "pol" }})
	want := "<ul>\n<li>Item 1</li>\n<li>Item 2</li>\n<li>Item 4</li>\n</ul>\n<pre><code>[- code]{.pol}\n</code></pre>\n"
	if std != want {
		t.Errorf("std: got\n%s\nwant\n%s", std, want)
	}
}

func TestLazyFenceIsText(t *testing.T) {
	got := render(t, "para\n::: a\n", Options{})
	if strings.Contains(got, "<div") {
		t.Errorf("an opening fence under a paragraph must stay text: %s", got)
	}
}

func TestSpansAndAttrs(t *testing.T) {
	src := "Hello [a *b* c]{.fw} and ![x](y.png){width=50%} [plain] {x}\n\n## Head {#hid .c}\n\n## Second {-}\n"
	got := render(t, src, Options{})
	for _, want := range []string{
		`Hello <span class="fw">a <em>b</em> c</span> and`,
		`style="width:50%"`,
		`[plain] {x}`,
		`<h2 id="hid" class="c">Head</h2>`,
		`<h2 class="unnumbered" id="second">Second</h2>`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in\n%s", want, got)
		}
	}
}

func TestFilterAndIDs(t *testing.T) {
	src := "::: pol\n# Titel\n:::\n\n::: fw\n# Titel\n:::\n\nText [nur pol]{.pol}.\n"
	keep := func(classes []string) bool {
		for _, c := range classes {
			if c == "fw" {
				return false
			}
		}
		return true
	}
	got := render(t, src, Options{Keep: keep, Demote: 1})
	if strings.Contains(got, `class="fw"`) || !strings.Contains(got, `<span class="pol">nur pol</span>`) {
		t.Errorf("filter: %s", got)
	}
	if !strings.Contains(got, `<h2 id="titel">Titel</h2>`) || strings.Contains(got, "titel-1") {
		t.Errorf("ids after filtering: %s", got)
	}
}

func TestCallout(t *testing.T) {
	src := "::: {.callout-warning}\n## Achtung\n\nBody\n:::\n\n::: callout-tip\nTip body\n:::\n"
	got := render(t, src, Options{Lang: "de"})
	for _, want := range []string{
		`<div class="callout callout-warning">`, `<div class="callout-title">Achtung</div>`,
		`<div class="callout-title">Tipp</div>`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in\n%s", want, got)
		}
	}
}

func TestContentVisible(t *testing.T) {
	src := "::: {.content-visible when-format=\"html\"}\nweb\n:::\n\n::: {.content-hidden when-format=\"html\"}\ndoc\n:::\n"
	got := render(t, src, Options{Formats: []string{"html"}})
	if !strings.Contains(got, "web") || strings.Contains(got, "doc") {
		t.Errorf("got %s", got)
	}
}

func TestSlidesDropped(t *testing.T) {
	got := render(t, "::: slide\n# S\n:::\n\nbook\n", Options{})
	if strings.Contains(got, "S</h1>") {
		t.Errorf("slide content leaked: %s", got)
	}
}

func TestRawAndCode(t *testing.T) {
	got := render(t, "```{=html}\n<b>raw</b>\n```\n\n```{.python}\nx = 1\n```\n\n```{=openxml}\n<w:p/>\n```\n", Options{})
	if !strings.Contains(got, "<b>raw</b>") || !strings.Contains(got, `class="language-python"`) || strings.Contains(got, "w:p") {
		t.Errorf("got %s", got)
	}
}

// An image alone in its paragraph is a figure with its alt text as the
// caption below it; an image among text, or without alt text, is not.
func TestImageCaption(t *testing.T) {
	got := render(t, "![A *fine* view](a.png){width=50%}\n\nSee ![icon](i.png) here.\n\n![](b.png)\n", Options{})
	for _, want := range []string{
		`<figure>`,
		`<figcaption>A fine view</figcaption></figure>`,
		`<p>See <img src="i.png" alt="icon" /> here.</p>`,
		`<p><img src="b.png" alt="" /></p>`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in\n%s", want, got)
		}
	}
	if strings.Count(got, "<figure>") != 1 || strings.Contains(got, "<p><figure>") {
		t.Errorf("got %s", got)
	}
}

func TestImageCaptionEscaped(t *testing.T) {
	got := render(t, "![a < b & c](a.png)\n", Options{})
	if !strings.Contains(got, `<figcaption>a &lt; b &amp; c</figcaption>`) {
		t.Errorf("got %s", got)
	}
}

// A callout without a title of its own is titled in the document's
// language: from the user's own translations where they name one, else
// from the ones folio ships, else in English.
func TestCalloutTitlesFollowTheLanguage(t *testing.T) {
	own := map[string]map[string]string{
		"fr":    {"note": "Remarque"},
		"de":    {"tip": "Hinweis am Rande"},
		"pt-BR": {"note": "Nota"},
	}
	for _, c := range []struct{ lang, typ, want string }{
		{"fr", "note", "Remarque"},
		{"fr-CA", "note", "Remarque"}, // a region falls back to its language
		{"FR", "note", "Remarque"},
		{"fr", "tip", "Tip"}, // what the user leaves out is English
		{"de", "tip", "Hinweis am Rande"},
		{"de", "note", "Hinweis"}, // shipped German, where the user names none
		{"de_AT", "warning", "Warnung"},
		{"", "caution", "Caution"},
		{"it", "important", "Important"},
		{"pt-br", "note", "Nota"}, // tags are compared regardless of case
	} {
		if got := CalloutTitles(own, c.lang)[c.typ]; got != c.want {
			t.Errorf("CalloutTitles(%q)[%q] = %q, want %q", c.lang, c.typ, got, c.want)
		}
	}

	src := "::: {.callout-note}\nBody\n:::\n\n::: {.callout-tip title=\"Eigener\"}\nBody\n:::\n"
	got := render(t, src, Options{Lang: "fr", CalloutTitles: own})
	for _, want := range []string{`<div class="callout-title">Remarque</div>`, `<div class="callout-title">Eigener</div>`} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in\n%s", want, got)
		}
	}
}

// An image's size comes from its width and height attributes or from the
// declarations of its style attribute, the later one winning, as the
// website's CSS has it (issue #147); so does any other CSS property, such
// as max-width (issue #219).
func TestAttrsStyle(t *testing.T) {
	for _, c := range []struct{ attrs, prop, want string }{
		{`{width=50%}`, "width", "50%"},
		{`{height=2cm}`, "height", "2cm"},
		{`{height=2cm}`, "width", ""},
		{`{style="width: 50%; height:3cm;"}`, "height", "3cm"},
		{`{style="border: 0; WIDTH : 4in"}`, "width", "4in"},
		{`{width=1cm style="width:2cm"}`, "width", "2cm"},
		{`{style="width:2cm" width=1cm}`, "width", "1cm"},
		{`{max-width=20em}`, "max-width", "20em"},
		{`{style="max-height: 3cm"}`, "max-height", "3cm"},
		{`{.x}`, "width", ""},
	} {
		a, _ := ParseAttrs(c.attrs)
		if got := a.Style(c.prop); got != c.want {
			t.Errorf("%s: %s %q, want %q", c.attrs, c.prop, got, c.want)
		}
	}
}

// Every key=value pair of an image is a CSS declaration of its style,
// unless it is one of an image's HTML attributes (issue #219).
func TestImageCSSAttrs(t *testing.T) {
	got := render(t, `![a](y.png){max-width=20em width=300 opacity=0.5 title="T" loading=lazy data-k=v fig-align=center}`+"\n", Options{})
	for _, want := range []string{
		`style="max-width:20em;width:300px;opacity:0.5"`,
		`title="T"`, `loading="lazy"`, `data-k="v"`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in\n%s", want, got)
		}
	}
	if strings.Contains(got, `max-width="`) || strings.Contains(got, "fig-align:") {
		t.Errorf("max-width is an HTML attribute or fig-align a CSS property:\n%s", got)
	}
}

// Attributes straight after an image at the end of a heading are the
// image's; only ones after a space are the heading's (issue #149).
func TestHeadingImageAttrs(t *testing.T) {
	got := render(t, "## Call ![](s.png){height=1.5em}\n\n## Icon ![](s.png) {#own}\n", Options{})
	for _, want := range []string{`style="height:1.5em"`, `<h2 id="own">`} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in\n%s", want, got)
		}
	}
	if strings.Contains(got, `<h2 height=`) {
		t.Errorf("the heading took the image's attributes:\n%s", got)
	}
}

// A fence may leave out the braces and the class's dot: `::: callout-note
// title="Side note"` is `::: {.callout-note title="Side note"}`. A fence
// that was not read as one left its text, and the colons of its closing
// fence, in the output (issue #183).
func TestDivWithoutBraces(t *testing.T) {
	for _, c := range []struct{ bare, braced string }{
		{"::: callout-note title=\"Side note\"\nBody\n:::\n", "::: {.callout-note title=\"Side note\"}\nBody\n:::\n"},
		{":::: note #n lang=de\nBody\n::::\n", ":::: {#n .note lang=de}\nBody\n::::\n"},
		{"::: .note .wide\nBody\n:::\n", "::: {.note .wide}\nBody\n:::\n"},
		{"::: note :::\nBody\n:::\n", "::: {.note}\nBody\n:::\n"},
		{"::: #top .note\nBody\n:::\n", "::: {#top .note}\nBody\n:::\n"},
		{"::: note title=\"{x}\"\nBody\n:::\n", "::: {.note title=\"{x}\"}\nBody\n:::\n"},
		{
			"::: explanation\n\n:::: callout-tip title='Tip'\nBody\n::::\n\nAfter\n:::\n",
			"::: {.explanation}\n\n:::: {.callout-tip title='Tip'}\nBody\n::::\n\nAfter\n:::\n",
		},
	} {
		got, want := render(t, c.bare, Options{}), render(t, c.braced, Options{})
		if got != want || strings.Contains(got, ":::") {
			t.Errorf("%q:\ngot\n%s\nwant\n%s", c.bare, got, want)
		}
	}
}

// Text after a fence that is not an attribute list leaves the line as it
// is: it does not open a div.
func TestDivFenceNotAttrs(t *testing.T) {
	for _, src := range []string{"::: note {x}\n", "::: a b\n", "::: a title=\"open\n"} {
		if got := render(t, src, Options{}); strings.Contains(got, "<div") {
			t.Errorf("%q opened a div:\n%s", src, got)
		}
	}
}
