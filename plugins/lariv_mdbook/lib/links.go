package lib

import (
	"bytes"
	"net/url"
	"path"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// RewriteLinks rewrites relative .md/.markdown links (including fragments) inside rendered
// chapter HTML to their corresponding .html output paths relative to the book root.
func RewriteLinks(rawHTML, currentSourcePath string) string {
	if strings.TrimSpace(rawHTML) == "" {
		return ""
	}
	wrapper := &html.Node{Type: html.ElementNode, DataAtom: atom.Div, Data: "div"}
	nodes, err := html.ParseFragment(strings.NewReader(rawHTML), wrapper)
	if err != nil {
		return rawHTML
	}
	for _, n := range nodes {
		wrapper.AppendChild(n)
	}
	curDir := path.Dir(path.Clean(currentSourcePath))
	if curDir == "." {
		curDir = ""
	}
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode && n.Data == "a" {
			for i := range n.Attr {
				if n.Attr[i].Key == "href" {
					n.Attr[i].Val = rewriteHref(n.Attr[i].Val, curDir)
				}
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(wrapper)
	var out bytes.Buffer
	for c := wrapper.FirstChild; c != nil; c = c.NextSibling {
		_ = html.Render(&out, c)
	}
	return out.String()
}

func rewriteHref(raw, curDir string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || strings.HasPrefix(trimmed, "#") || strings.HasPrefix(trimmed, "/") {
		return raw
	}
	u, err := url.Parse(trimmed)
	if err != nil || u.Scheme != "" || u.Host != "" {
		return raw
	}
	ext := strings.ToLower(path.Ext(u.Path))
	if ext != ".md" && ext != ".markdown" {
		return raw
	}
	joined := path.Clean(path.Join(curDir, u.Path))
	if strings.HasPrefix(joined, "..") {
		return raw
	}
	target := markdownToHTMLPath(joined)
	rel := relativePath(curDir, target)
	u.Path = rel
	return u.String()
}

// relativePath computes a POSIX relative path from fromDir to target (both relative to book root).
func relativePath(fromDir, target string) string {
	if fromDir == "" || fromDir == "." {
		return target
	}
	fromParts := strings.Split(path.Clean(fromDir), "/")
	toParts := strings.Split(path.Clean(target), "/")
	common := 0
	for common < len(fromParts) && common < len(toParts) && fromParts[common] == toParts[common] {
		common++
	}
	var parts []string
	for i := common; i < len(fromParts); i++ {
		parts = append(parts, "..")
	}
	parts = append(parts, toParts[common:]...)
	if len(parts) == 0 {
		return path.Base(target)
	}
	return strings.Join(parts, "/")
}

// ExtractPlainText extracts normalized plain text from rendered HTML for client-side search.
func ExtractPlainText(rawHTML string) string {
	if rawHTML == "" {
		return ""
	}
	z := html.NewTokenizer(strings.NewReader(rawHTML))
	var b strings.Builder
	skipDepth := 0
	for {
		tt := z.Next()
		switch tt {
		case html.ErrorToken:
			return strings.Join(strings.Fields(b.String()), " ")
		case html.StartTagToken:
			tn, _ := z.TagName()
			tag := strings.ToLower(string(tn))
			if tag == "script" || tag == "style" {
				skipDepth++
			}
		case html.EndTagToken:
			tn, _ := z.TagName()
			tag := strings.ToLower(string(tn))
			if (tag == "script" || tag == "style") && skipDepth > 0 {
				skipDepth--
			}
			if skipDepth == 0 {
				b.WriteByte(' ')
			}
		case html.TextToken:
			if skipDepth == 0 {
				b.Write(z.Text())
				b.WriteByte(' ')
			}
		}
	}
}
