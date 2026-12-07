package markdown

import (
	"regexp"
	"slices"
	"strings"
)

// spanSyntax is a bracketed span, `[text]{attrs}`, with brackets nested
// one level deep in its text.
var spanSyntax = regexp.MustCompile(`\[(?:[^\[\]]|\[[^\[\]]*\])*\](\{[^{}]*\})`)

// Source returns a page's Markdown as its website page shows it (issue
// #229): without front matter, HTML comments, todo marks, and the divs
// and spans of conditional content that o's Keep and Formats drop, as
// Prepare drops them. Fenced and inline code stay as written.
func Source(src string, o Options) string {
	src = strings.ReplaceAll(strings.TrimPrefix(src, "\ufeff"), "\r\n", "\n")
	src = stripFrontMatter(src)
	drop := dropper(o.Keep, formatSet(o.Formats))
	var (
		out     strings.Builder
		code    fenceTracker
		divs    []bool // per open div, whether it is dropped
		comment bool   // in an HTML comment that runs on over lines
		blank   = true // the last line written is blank
	)
	for _, line := range strings.SplitAfter(src, "\n") {
		if line == "" {
			continue
		}
		if comment {
			i := strings.Index(line, "-->")
			if i < 0 {
				continue
			}
			line, comment = line[i+3:], false
			if strings.TrimSpace(line) == "" {
				continue
			}
		}
		dropped := slices.Contains(divs, true)
		isCode := code.step([]byte(line))
		if !isCode {
			body := strings.TrimRight(line, " \t\n")
			if m := openFence.FindStringSubmatch(body); m != nil {
				if a, ok := fenceAttrs(m[1]); ok {
					divs = append(divs, dropped || drop(a))
					dropped = divs[len(divs)-1]
				}
			} else if closeFence.MatchString(body) && len(divs) > 0 {
				divs = divs[:len(divs)-1]
			} else {
				was := strings.TrimSpace(line) != ""
				line, comment = stripInline(line, drop)
				if was && strings.TrimSpace(line) == "" {
					continue
				}
			}
		}
		isBlank := strings.TrimSpace(line) == ""
		if dropped || !isCode && isBlank && blank {
			continue
		}
		out.WriteString(line)
		blank = isBlank && !isCode
	}
	if s := out.String(); s != "" && !strings.HasSuffix(s, "\n") {
		return s + "\n"
	}
	return out.String()
}

// stripFrontMatter takes the YAML front matter off the start of src.
func stripFrontMatter(src string) string {
	if !strings.HasPrefix(src, "---\n") {
		return src
	}
	for _, end := range []string{"\n---\n", "\n...\n"} {
		if i := strings.Index(src[3:], end); i >= 0 {
			return src[3+i+len(end):]
		}
	}
	return src
}

// stripInline takes the HTML comments, todo marks and dropped spans out
// of a line outside fenced code, leaving its code spans alone. It reports
// whether a comment is still open at the end of the line.
func stripInline(line string, drop func(Attrs) bool) (string, bool) {
	var b strings.Builder
	for line != "" {
		text, code, rest := line, "", ""
		if i := strings.IndexByte(line, '`'); i >= 0 {
			n := len(line[i:]) - len(strings.TrimLeft(line[i:], "`"))
			text, code, rest = line[:i], line[i:i+n], line[i+n:]
			if j := strings.Index(rest, code); j >= 0 {
				code, rest = line[i:i+n+j+n], rest[j+n:]
			}
		}
		text, open := stripText(text, drop)
		b.WriteString(text)
		if open {
			return strings.TrimRight(b.String(), " \t") + "\n", true
		}
		b.WriteString(code)
		line = rest
	}
	return b.String(), false
}

// stripText takes the HTML comments, todo marks and dropped spans out of
// text without code. It reports whether a comment is left open.
func stripText(s string, drop func(Attrs) bool) (string, bool) {
	for {
		i := strings.Index(s, "<!--")
		if i < 0 {
			break
		}
		j := strings.Index(s[i+4:], "-->")
		if j < 0 {
			return s[:i], true
		}
		s = s[:i] + s[i+4+j+3:]
	}
	s = strings.ReplaceAll(s, TodoMark, "")
	return spanSyntax.ReplaceAllStringFunc(s, func(m string) string {
		if a, ok := ParseAttrs(spanSyntax.FindStringSubmatch(m)[1]); ok && drop(a) {
			return ""
		}
		return m
	}), false
}
