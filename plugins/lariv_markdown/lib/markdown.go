package lib

import (
	"io"

	"github.com/gomarkdown/markdown"
	"github.com/gomarkdown/markdown/ast"
	mdhtml "github.com/gomarkdown/markdown/html"
	"github.com/gomarkdown/markdown/parser"
)

// Extensions enables all safe gomarkdown parser features while omitting
// file-inclusion and other risky extensions (such as Includes and Mmark).
const Extensions = parser.Tables |
	parser.FencedCode |
	parser.Autolink |
	parser.Strikethrough |
	parser.LaxHTMLBlocks |
	parser.SpaceHeadings |
	parser.HardLineBreak |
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

// RenderSafe converts Markdown to HTML with SkipHTML and Safelink enabled to prevent XSS.
func RenderSafe(raw string) string {
	if raw == "" {
		return ""
	}
	p := parser.NewWithExtensions(Extensions)
	doc := p.Parse([]byte(raw))
	renderer := mdhtml.NewRenderer(mdhtml.RendererOptions{
		Flags: mdhtml.CommonFlags | mdhtml.SkipHTML | mdhtml.Safelink | mdhtml.FootnoteReturnLinks,
		RenderNodeHook: func(w io.Writer, node ast.Node, entering bool) (ast.WalkStatus, bool) {
			// gomarkdown's Safelink check runs on link.Destination ("1", "note") before
			// FootnoteRef prefixes "#fn:", which turns footnote refs into <tt></tt>.
			if link, ok := node.(*ast.Link); ok && link.NoteID != 0 {
				if entering {
					_, _ = io.WriteString(w, mdhtml.FootnoteRef("", link))
				}
				return ast.SkipChildren, true
			}
			return ast.GoToNext, false
		},
	})
	return string(markdown.Render(doc, renderer))
}
