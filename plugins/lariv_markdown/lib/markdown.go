package lib

import (
	"bytes"
	stdhtml "html"
	"io"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/gomarkdown/markdown"
	"github.com/gomarkdown/markdown/ast"
	mdhtml "github.com/gomarkdown/markdown/html"
	"github.com/gomarkdown/markdown/parser"
	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// Extensions enables all safe gomarkdown parser features while omitting
// file-inclusion and other risky extensions (such as Includes and Mmark).
const Extensions = parser.Tables |
	parser.FencedCode |
	parser.Autolink |
	parser.Strikethrough |
	parser.LaxHTMLBlocks |
	parser.SpaceHeadings |
	parser.NonBlockingSpace |
	parser.TabSizeEight |
	parser.Footnotes |
	parser.NoEmptyLineBeforeBlock |
	parser.HeadingIDs |
	parser.Titleblock |
	parser.AutoHeadingIDs |
	parser.BackslashLineBreak |
	parser.DefinitionLists |
	parser.MathJax |
	parser.OrderedListStart |
	parser.Attributes |
	parser.SuperSubscript

var alignedHTMLBlockRe = regexp.MustCompile(`(?is)^\s*<(p|h[1-6])\s+style=["']text-align:\s*(left|center|right|justify)\s*;?["']\s*>([\s\S]*)</(p|h[1-6])>\s*$`)

type mathSpan struct {
	display bool
	tex     string
}

var amsEnvs = []string{
	"equation*",
	"equation",
	"align*",
	"align",
	"alignat*",
	"alignat",
	"gather*",
	"gather",
	"CD",
}

// RenderSafe converts Markdown to sanitized HTML. It enables Extensions, preserves
// LaTeX math spans ($$...$$, \[...\], \(...\), $...$, and standard AMS environments)
// outside code blocks/spans, preserves footnote references across gomarkdown's Safelink
// check, renders inline Markdown inside text-aligned <p>/<h1>-<h6> blocks, strips
// dangerous subtrees and event handlers, restricts href/src schemes, and filters inline
// style to text-align.
func RenderSafe(raw string) string {
	if raw == "" {
		return ""
	}
	// Extract math before gomarkdown parses so LaTeX backslashes, underscores,
	// ampersands, and angle brackets are preserved verbatim, and disable gomarkdown's
	// permissive MathJax extension so leftover currency signs are never misparsed.
	prepared, prefix, spans := extractMath(raw)
	p := parser.NewWithExtensions(Extensions &^ parser.MathJax)
	doc := p.Parse([]byte(prepared))
	renderer := mdhtml.NewRenderer(mdhtml.RendererOptions{
		Flags: mdhtml.CommonFlags | mdhtml.Safelink | mdhtml.FootnoteReturnLinks,
		RenderNodeHook: func(w io.Writer, node ast.Node, entering bool) (ast.WalkStatus, bool) {
			// gomarkdown's Safelink check runs on link.Destination ("1", "note") before
			// FootnoteRef prefixes "#fn:", which turns footnote refs into <tt></tt>.
			if link, ok := node.(*ast.Link); ok && link.NoteID != 0 {
				if entering {
					_, _ = io.WriteString(w, mdhtml.FootnoteRef("", link))
				}
				return ast.SkipChildren, true
			}
			if block, ok := node.(*ast.HTMLBlock); ok && entering {
				if m := alignedHTMLBlockRe.FindSubmatch(block.Literal); m != nil && strings.EqualFold(string(m[1]), string(m[4])) {
					tag := strings.ToLower(string(m[1]))
					align := strings.ToLower(string(m[2]))
					inner := renderInlineMarkdown(string(m[3]))
					_, _ = io.WriteString(w, "<"+tag+` style="text-align: `+align+`">`+inner+"</"+tag+">\n")
					return ast.SkipChildren, true
				}
			}
			return ast.GoToNext, false
		},
	})
	sanitized := sanitizeHTML(string(markdown.Render(doc, renderer)))
	if len(spans) == 0 {
		return sanitized
	}
	return restoreMath(sanitized, prefix, spans)
}

func mathPlaceholderPrefix(raw string) string {
	prefix := "LARIVMATH"
	for strings.Contains(raw, prefix) {
		prefix += "X"
	}
	return prefix
}

func isASCIIWhitespace(b byte) bool {
	return b == ' ' || b == '\t' || b == '\n' || b == '\r'
}

func isASCIIDigit(b byte) bool {
	return b >= '0' && b <= '9'
}

func parseFenceOpen(line string) (byte, int, bool) {
	i := 0
	for i < len(line) && i < 3 && line[i] == ' ' {
		i++
	}
	if i >= len(line) || (line[i] != '`' && line[i] != '~') {
		return 0, 0, false
	}
	ch := line[i]
	j := i
	for j < len(line) && line[j] == ch {
		j++
	}
	n := j - i
	if n < 3 {
		return 0, 0, false
	}
	// Backtick info strings cannot contain backticks per CommonMark.
	if ch == '`' && strings.IndexByte(line[j:], '`') >= 0 {
		return 0, 0, false
	}
	return ch, n, true
}

func isFenceClose(line string, ch byte, minLen int) bool {
	i := 0
	for i < len(line) && i < 3 && line[i] == ' ' {
		i++
	}
	j := i
	for j < len(line) && line[j] == ch {
		j++
	}
	if j-i < minLen {
		return false
	}
	for k := j; k < len(line); k++ {
		if line[k] != ' ' && line[k] != '\t' && line[k] != '\r' {
			return false
		}
	}
	return true
}

func findClosingDelim(s string, start int, delim string) int {
	for i := start; i <= len(s)-len(delim); i++ {
		if strings.HasPrefix(s[i:], delim) {
			return i
		}
		if s[i] == '\\' && i+1 < len(s) {
			i++
		}
	}
	return -1
}

func findClosingInlineDollar(s string, start int) int {
	for i := start; i < len(s); i++ {
		switch s[i] {
		case '\\':
			if i+1 < len(s) {
				i++
			}
		case '\n':
			// Reject inline math spanning a blank line (paragraph break).
			j := i + 1
			for j < len(s) && (s[j] == ' ' || s[j] == '\t' || s[j] == '\r') {
				j++
			}
			if j < len(s) && s[j] == '\n' {
				return -1
			}
		case '$':
			if i == start {
				return -1
			}
			if isASCIIWhitespace(s[i-1]) {
				return -1
			}
			if i+1 < len(s) && isASCIIDigit(s[i+1]) {
				return -1
			}
			return i
		}
	}
	return -1
}

func matchAMSEnv(s string, start int) (end int, ok bool) {
	if !strings.HasPrefix(s[start:], `\begin{`) {
		return 0, false
	}
	rest := s[start+len(`\begin{`):]
	for _, env := range amsEnvs {
		openEnd := env + "}"
		if !strings.HasPrefix(rest, openEnd) {
			continue
		}
		closeTag := `\end{` + env + `}`
		closeIdx := strings.Index(s[start+len(`\begin{`)+len(openEnd):], closeTag)
		if closeIdx < 0 {
			return 0, false
		}
		return start + len(`\begin{`) + len(openEnd) + closeIdx + len(closeTag), true
	}
	return 0, false
}

func extractMath(raw string) (string, string, []mathSpan) {
	if !strings.ContainsAny(raw, `$\\`) {
		return raw, "", nil
	}
	prefix := mathPlaceholderPrefix(raw)
	var spans []mathSpan
	var out strings.Builder
	out.Grow(len(raw))

	addSpan := func(display bool, tex string) {
		token := prefix + strconv.Itoa(len(spans)) + "END"
		spans = append(spans, mathSpan{display: display, tex: tex})
		out.WriteString(token)
	}

	atLineStart := true
	inFence := false
	var fenceChar byte
	fenceLen := 0

	for i := 0; i < len(raw); {
		if atLineStart {
			lineEnd := strings.IndexByte(raw[i:], '\n')
			var line string
			nextLine := len(raw)
			if lineEnd >= 0 {
				line = raw[i : i+lineEnd]
				nextLine = i + lineEnd + 1
			} else {
				line = raw[i:]
			}
			if inFence {
				out.WriteString(raw[i:nextLine])
				if isFenceClose(line, fenceChar, fenceLen) {
					inFence = false
				}
				i = nextLine
				continue
			}
			if ch, n, ok := parseFenceOpen(line); ok {
				inFence = true
				fenceChar = ch
				fenceLen = n
				out.WriteString(raw[i:nextLine])
				i = nextLine
				continue
			}
			atLineStart = false
		}

		ch := raw[i]
		if ch == '\n' {
			out.WriteByte(ch)
			atLineStart = true
			i++
			continue
		}

		// Preserve inline code spans verbatim.
		if ch == '`' {
			j := i
			for j < len(raw) && raw[j] == '`' {
				j++
			}
			ticks := raw[i:j]
			end := -1
			for k := j; k <= len(raw)-len(ticks); k++ {
				if raw[k] != '`' {
					continue
				}
				m := k
				for m < len(raw) && raw[m] == '`' {
					m++
				}
				if m-k == len(ticks) {
					end = m
					break
				}
				k = m - 1
			}
			if end >= 0 {
				chunk := raw[i:end]
				out.WriteString(chunk)
				atLineStart = strings.HasSuffix(chunk, "\n")
				i = end
				continue
			}
			out.WriteString(ticks)
			i = j
			continue
		}

		if ch == '\\' && i+1 < len(raw) {
			switch {
			case raw[i+1] == '[':
				if end := findClosingDelim(raw, i+2, `\]`); end >= 0 {
					tex := raw[i+2 : end]
					if strings.TrimSpace(tex) != "" {
						addSpan(true, tex)
						i = end + 2
						continue
					}
				}
			case raw[i+1] == '(':
				if end := findClosingDelim(raw, i+2, `\)`); end >= 0 {
					tex := raw[i+2 : end]
					if strings.TrimSpace(tex) != "" {
						addSpan(false, tex)
						i = end + 2
						continue
					}
				}
			case raw[i+1] == 'b':
				if end, ok := matchAMSEnv(raw, i); ok {
					addSpan(true, raw[i:end])
					i = end
					continue
				}
			}
			// Preserve escaped sequences (e.g. \\, \$, \`, \\$).
			out.WriteString(raw[i : i+2])
			atLineStart = raw[i+1] == '\n'
			i += 2
			continue
		}

		if ch == '$' {
			if i+1 < len(raw) && raw[i+1] == '$' {
				if end := findClosingDelim(raw, i+2, "$$"); end >= 0 {
					tex := raw[i+2 : end]
					if strings.TrimSpace(tex) != "" {
						addSpan(true, tex)
						i = end + 2
						continue
					}
				}
				out.WriteString("$$")
				i += 2
				continue
			}
			if i+1 < len(raw) && !isASCIIWhitespace(raw[i+1]) {
				if end := findClosingInlineDollar(raw, i+1); end >= 0 {
					tex := raw[i+1 : end]
					if strings.TrimSpace(tex) != "" {
						addSpan(false, tex)
						i = end + 1
						continue
					}
				}
			}
		}

		out.WriteByte(ch)
		i++
	}

	if len(spans) == 0 {
		return raw, "", nil
	}
	return out.String(), prefix, spans
}

func restoreMath(sanitized, prefix string, spans []mathSpan) string {
	oldnew := make([]string, 0, len(spans)*2)
	for i, s := range spans {
		token := prefix + strconv.Itoa(i) + "END"
		escaped := stdhtml.EscapeString(s.tex)
		var repl string
		if s.display {
			repl = `<span class="math display">\[` + escaped + `\]</span>`
		} else {
			repl = `<span class="math inline">\(` + escaped + `\)</span>`
		}
		oldnew = append(oldnew, token, repl)
	}
	return strings.NewReplacer(oldnew...).Replace(sanitized)
}

// renderInlineMarkdown renders inner Markdown and unwraps a single outer <p>
// so aligned headings and paragraphs keep valid phrasing content.
func renderInlineMarkdown(raw string) string {
	rendered := strings.TrimSpace(RenderSafe(raw))
	if strings.HasPrefix(rendered, "<p>") && strings.HasSuffix(rendered, "</p>") && strings.Count(rendered, "<p>") == 1 {
		return strings.TrimSuffix(strings.TrimPrefix(rendered, "<p>"), "</p>")
	}
	return rendered
}

var dropSubtreeTags = map[string]bool{
	"script": true, "style": true, "iframe": true, "object": true,
	"embed": true, "applet": true, "svg": true, "math": true,
	"form": true, "input": true, "button": true, "textarea": true,
	"select": true, "option": true, "meta": true, "link": true, "base": true,
}

var allowedTags = map[string]bool{
	"p": true, "div": true, "span": true, "br": true, "hr": true,
	"h1": true, "h2": true, "h3": true, "h4": true, "h5": true, "h6": true,
	"blockquote": true, "pre": true, "code": true, "strong": true, "b": true,
	"em": true, "i": true, "u": true, "s": true, "del": true, "ins": true,
	"sup": true, "sub": true, "mark": true, "small": true, "kbd": true, "tt": true,
	"ul": true, "ol": true, "li": true, "dl": true, "dt": true, "dd": true,
	"table": true, "thead": true, "tbody": true, "tfoot": true, "tr": true, "th": true, "td": true,
	"a": true, "img": true, "figure": true, "figcaption": true,
}

var allowedAttrs = map[string]bool{
	"id": true, "class": true, "title": true, "alt": true,
	"colspan": true, "rowspan": true, "start": true, "type": true,
	"reversed": true, "width": true, "height": true,
}

func sanitizeHTML(raw string) string {
	if raw == "" {
		return ""
	}
	ctxNode := &html.Node{Type: html.ElementNode, DataAtom: atom.Body, Data: "body"}
	nodes, err := html.ParseFragment(strings.NewReader(raw), ctxNode)
	if err != nil {
		return ""
	}
	for _, n := range nodes {
		ctxNode.AppendChild(n)
	}
	sanitizeNode(ctxNode)
	var out bytes.Buffer
	for c := ctxNode.FirstChild; c != nil; c = c.NextSibling {
		_ = html.Render(&out, c)
	}
	return out.String()
}

// sanitizeNode drops dangerous element subtrees and comments, unwraps unknown
// tags while keeping their sanitized children, and filters attributes in place.
func sanitizeNode(n *html.Node) {
	for c := n.FirstChild; c != nil; {
		next := c.NextSibling
		if c.Type == html.ElementNode {
			tag := strings.ToLower(c.Data)
			if dropSubtreeTags[tag] {
				n.RemoveChild(c)
				c = next
				continue
			}
			sanitizeNode(c)
			if !allowedTags[tag] {
				for gc := c.FirstChild; gc != nil; {
					gcNext := gc.NextSibling
					c.RemoveChild(gc)
					n.InsertBefore(gc, c)
					gc = gcNext
				}
				n.RemoveChild(c)
				c = next
				continue
			}
			c.Attr = filterAttrs(tag, c.Attr)
		} else if c.Type == html.CommentNode {
			n.RemoveChild(c)
		}
		c = next
	}
}

func filterAttrs(tag string, attrs []html.Attribute) []html.Attribute {
	out := make([]html.Attribute, 0, len(attrs))
	for _, a := range attrs {
		if a.Namespace != "" {
			continue
		}
		key := strings.ToLower(a.Key)
		if strings.HasPrefix(key, "on") {
			continue
		}
		switch key {
		case "href":
			if tag == "a" && isSafeURL(a.Val) {
				out = append(out, a)
			}
		case "src":
			if tag == "img" && isSafeURL(a.Val) {
				out = append(out, a)
			}
		case "style":
			if safe := sanitizeStyle(a.Val); safe != "" {
				a.Val = safe
				out = append(out, a)
			}
		default:
			if allowedAttrs[key] {
				out = append(out, a)
			}
		}
	}
	return out
}

// isSafeURL permits relative references (#, /, ./, ../, or empty scheme) and
// http, https, or mailto URLs.
func isSafeURL(raw string) bool {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return false
	}
	if strings.HasPrefix(trimmed, "#") || strings.HasPrefix(trimmed, "/") || strings.HasPrefix(trimmed, "./") || strings.HasPrefix(trimmed, "../") {
		return true
	}
	u, err := url.Parse(trimmed)
	if err != nil {
		return false
	}
	if u.Scheme == "" {
		return true
	}
	switch strings.ToLower(u.Scheme) {
	case "http", "https", "mailto":
		return true
	default:
		return false
	}
}

func sanitizeStyle(raw string) string {
	var parts []string
	for _, decl := range strings.Split(raw, ";") {
		kv := strings.SplitN(decl, ":", 2)
		if len(kv) != 2 {
			continue
		}
		prop := strings.ToLower(strings.TrimSpace(kv[0]))
		val := strings.ToLower(strings.TrimSpace(kv[1]))
		if prop == "text-align" {
			switch val {
			case "left", "center", "right", "justify":
				parts = append(parts, "text-align: "+val)
			}
		}
	}
	return strings.Join(parts, "; ")
}
