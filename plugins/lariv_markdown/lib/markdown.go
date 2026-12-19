package lib

import (
	"bytes"
	"io"
	"net/url"
	"regexp"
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

// RenderSafe converts Markdown to sanitized HTML. It enables Extensions, preserves
// footnote references across gomarkdown's Safelink check, renders inline Markdown
// inside text-aligned <p>/<h1>-<h6> blocks, strips dangerous subtrees and event
// handlers, restricts href/src schemes, and filters inline style to text-align.
func RenderSafe(raw string) string {
	if raw == "" {
		return ""
	}
	p := parser.NewWithExtensions(Extensions)
	doc := p.Parse([]byte(raw))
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
	return sanitizeHTML(string(markdown.Render(doc, renderer)))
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
