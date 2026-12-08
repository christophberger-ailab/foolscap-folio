package markdown

import (
	"html"
	"strings"

	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/renderer"
	"github.com/yuin/goldmark/util"
)

func htmlRenderers() renderer.Option {
	return renderer.WithNodeRenderers(util.Prioritized(htmlRenderer{}, 100))
}

type htmlRenderer struct{}

func (htmlRenderer) RegisterFuncs(r renderer.NodeRendererFuncRegisterer) {
	r.Register(ast.KindParagraph, renderParagraph)
	r.Register(KindDiv, renderDiv)
	r.Register(KindSpan, renderSpan)
	r.Register(KindTodo, renderTodo)
	r.Register(KindComment, renderComment)
	r.Register(KindRaw, renderRaw)
	r.Register(KindDiagram, renderDiagram)
	r.Register(ast.KindFencedCodeBlock, renderFencedCode)
}

func writeAttrs(w util.BufWriter, a Attrs, extraClasses ...string) {
	if a.ID != "" {
		w.WriteString(` id="` + html.EscapeString(a.ID) + `"`)
	}
	classes := append(append([]string(nil), extraClasses...), a.Classes...)
	if len(classes) > 0 {
		w.WriteString(` class="` + html.EscapeString(strings.Join(classes, " ")) + `"`)
	}
	var style []string
	for _, kv := range a.KV {
		k := kv[0]
		switch k {
		case "title", "collapse", "appearance", "icon":
			continue
		case "style":
			style = append(style, kv[1])
			continue
		case "color", "foreground-color", "background-color":
			if c, ok := hexColor(kv[1]); ok {
				style = append(style, strings.TrimPrefix(k, "foreground-")+":#"+c)
				continue
			}
		}
		if !strings.HasPrefix(k, "data-") && k != "lang" && k != "dir" {
			k = "data-" + k
		}
		w.WriteString(" " + html.EscapeString(k) + `="` + html.EscapeString(kv[1]) + `"`)
	}
	if len(style) > 0 {
		w.WriteString(` style="` + html.EscapeString(strings.Join(style, ";")) + `"`)
	}
}

func renderDiv(w util.BufWriter, src []byte, n ast.Node, entering bool) (ast.WalkStatus, error) {
	d := n.(*Div)
	if IsPageBreak(d) {
		if entering {
			w.WriteString("<div class=\"page-break\"></div>\n")
		}
		return ast.WalkSkipChildren, nil
	}
	if c, ok := CalloutOf(d); ok {
		if entering {
			w.WriteString(`<div`)
			classes := []string{"callout"}
			if c.Type != "" {
				classes = append(classes, "callout-"+c.Type)
			}
			writeAttrs(w, calloutAttrs(d.Attrs), classes...)
			w.WriteString(">\n")
			if c.Title != "" {
				w.WriteString(`<div class="callout-title">` + html.EscapeString(c.Title) + "</div>\n")
			}
			w.WriteString(`<div class="callout-body">` + "\n")
		} else {
			w.WriteString("</div>\n</div>\n")
		}
		return ast.WalkContinue, nil
	}
	if entering {
		w.WriteString("<div")
		writeAttrs(w, d.Attrs)
		w.WriteString(">\n")
	} else {
		w.WriteString("</div>\n")
	}
	return ast.WalkContinue, nil
}

// calloutAttrs are the attributes a callout's div is written with: its id,
// and its color and background color as the CSS variables the website draws
// its frame and its title's or body's background with (issue #239).
func calloutAttrs(a Attrs) Attrs {
	var style []string
	if c, ok := a.Color(); ok {
		style = append(style, "--callout:#"+c)
	}
	if c, ok := a.Background(); ok {
		style = append(style, "--callout-bg:#"+c)
	}
	out := Attrs{ID: a.ID}
	if len(style) > 0 {
		out.KV = [][2]string{{"style", strings.Join(style, ";")}}
	}
	return out
}

// KindRaw is the node kind of a Raw block.
var KindRaw = ast.NewNodeKind("Raw")

// Raw is a block of HTML a writer generated, written out as it stands.
type Raw struct {
	ast.BaseBlock
	HTML string
}

// Kind implements ast.Node.
func (n *Raw) Kind() ast.NodeKind { return KindRaw }

// Dump implements ast.Node.
func (n *Raw) Dump(source []byte, level int) { ast.DumpHelper(n, source, level, nil, nil) }

func renderRaw(w util.BufWriter, src []byte, n ast.Node, entering bool) (ast.WalkStatus, error) {
	if entering {
		w.WriteString(n.(*Raw).HTML)
	}
	return ast.WalkSkipChildren, nil
}

func renderSpan(w util.BufWriter, src []byte, n ast.Node, entering bool) (ast.WalkStatus, error) {
	s := n.(*Span)
	if entering {
		w.WriteString("<span")
		writeAttrs(w, s.Attrs)
		w.WriteString(">")
	} else {
		w.WriteString("</span>")
	}
	return ast.WalkContinue, nil
}

func renderFencedCode(w util.BufWriter, src []byte, n ast.Node, entering bool) (ast.WalkStatus, error) {
	if !entering {
		return ast.WalkContinue, nil
	}
	cb := n.(*ast.FencedCodeBlock)
	info := CodeInfo(cb, src)
	body := codeLines(cb, src)
	if info.Raw != "" {
		if info.Raw == "html" {
			w.WriteString(body)
		}
		return ast.WalkSkipChildren, nil
	}
	w.WriteString("<pre")
	if info.Lang != "" {
		w.WriteString(` class="sourceCode ` + html.EscapeString(info.Lang) + `"`)
	}
	w.WriteString("><code")
	if info.Lang != "" {
		w.WriteString(` class="language-` + html.EscapeString(info.Lang) + `"`)
	}
	w.WriteString(">")
	w.WriteString(html.EscapeString(body))
	w.WriteString("</code></pre>\n")
	return ast.WalkSkipChildren, nil
}

func codeLines(cb ast.Node, src []byte) string {
	var b strings.Builder
	lines := cb.Lines()
	for i := 0; i < lines.Len(); i++ {
		seg := lines.At(i)
		b.Write(seg.Value(src))
	}
	return b.String()
}

// Code returns the text of a code block.
func Code(cb ast.Node, src []byte) string { return codeLines(cb, src) }

// CodeBlockInfo is what a fenced code block's info string says.
type CodeBlockInfo struct {
	// Lang is the language, from ```go, ```{python} or ```{.python}.
	Lang string
	// Raw is the target format of a raw block, ```{=html}.
	Raw   string
	Attrs Attrs
}

// CodeInfo reads a fenced code block's info string.
func CodeInfo(cb *ast.FencedCodeBlock, src []byte) CodeBlockInfo {
	var info CodeBlockInfo
	if cb.Info == nil {
		return info
	}
	s := strings.TrimSpace(string(cb.Info.Segment.Value(src)))
	if s == "" {
		return info
	}
	if strings.HasPrefix(s, "{") {
		if a, ok := ParseAttrs(s); ok {
			info.Attrs = a
			for _, c := range a.Classes {
				if strings.HasPrefix(c, "=") {
					info.Raw = c[1:]
					return info
				}
			}
			if len(a.Classes) > 0 {
				info.Lang = a.Classes[0]
			}
			return info
		}
		// ```{python} and ```{python echo=false}
		inner := strings.Fields(strings.Trim(s, "{}"))
		if len(inner) > 0 {
			info.Lang = inner[0]
		}
		return info
	}
	info.Lang = strings.Fields(s)[0]
	return info
}
