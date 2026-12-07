package markdown

import (
	"slices"
	"testing"
)

// The Markdown of a website page is its source as the page shows it:
// without front matter, HTML comments, todo marks and the conditional
// content the render drops; code is left as written (issue #229).
func TestSource(t *testing.T) {
	keep := func(cs []string) bool { return !slices.Contains(cs, "admin") }
	for _, c := range []struct{ name, src, want string }{
		{"front matter", "---\ntitle: T\n---\n\n# T\n", "# T\n"},
		{"comment", "a <!-- secret --> b\n", "a  b\n"},
		{"block comment", "a\n\n<!--\nsecret\n-->\n\nb\n", "a\n\nb\n"},
		{"comment marker", "<!-- << {#c1 author=\"X\"} why? -->passage<!-- >> -->\n", "passage\n"},
		{"todo", "Fix ==TODO== this.\n", "Fix  this.\n"},
		{"dropped div", "a\n\n::: {.admin}\nsecret\n:::\n\nb\n", "a\n\nb\n"},
		{"kept div", "::: {.user}\nshown\n:::\n", "::: {.user}\nshown\n:::\n"},
		{"nested dropped", ":::: outer\n::: admin\nx\n\n:::\ny\n::::\n", ":::: outer\ny\n::::\n"},
		{"slide", "::: {.notes}\nspeaker\n:::\nz\n", "z\n"},
		{"format", "::: {.content-visible when-format=\"pdf\"}\npdf\n:::\nz\n", "z\n"},
		{"span", "a [secret]{.admin} b [ok]{.user}\n", "a  b [ok]{.user}\n"},
		{"code", "```\n<!-- c --> ==TODO==\n::: admin\n```\n", "```\n<!-- c --> ==TODO==\n::: admin\n```\n"},
		{"code in dropped div", "::: admin\n```\n:::\n```\n:::\nz\n", "z\n"},
		{"code span", "`<!-- c --> ==TODO==` x<!-- y -->\n", "`<!-- c --> ==TODO==` x\n"},
		{"open comment", "a <!-- b\nc --> d\n", "a\n d\n"},
		{"final newline", "x", "x\n"},
		{"crlf", "---\r\ntitle: T\r\n---\r\n\r\nx\r\n", "x\n"},
	} {
		if got := Source(c.src, Options{Keep: keep, Formats: []string{"html"}}); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}
