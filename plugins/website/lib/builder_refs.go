package lib

import (
	"context"
	"io"
	"strings"

	"github.com/lariv-in/lariv/core"
)

// RouteRefParts stores classified header/footer reference templates linked to a route.
type RouteRefParts struct {
	HeaderPath string
	HeaderSrc  string
	FooterPath string
	FooterSrc  string
}

// ExtractedPageContent separates leading/trailing template include lines from editable body HTML.
type ExtractedPageContent struct {
	Content         string
	LeadingInclude  string
	TrailingInclude string
}

// HeaderFragment holds the extracted <head> assets and <body> markup from a header reference file.
type HeaderFragment struct {
	HeadHTML string
	BodyHTML string
}

func readVNodeText(ctx context.Context, app *core.App, nodeID int64) (string, error) {
	info, rc, err := fsOpenNode(ctx, app, nodeID)
	if err != nil {
		return "", err
	}
	defer rc.Close()
	_ = info
	raw, err := io.ReadAll(rc)
	if err != nil {
		return "", err
	}
	return string(raw), nil
}

// loadRouteRefParts loads referenced VNodes for a route and classifies header/footer partials by name.
func loadRouteRefParts(ctx context.Context, app *core.App, routeID int64) (RouteRefParts, error) {
	refIDs, err := getRouteReferences(ctx, app, routeID)
	if err != nil {
		return RouteRefParts{}, err
	}
	var parts RouteRefParts
	for _, refID := range refIDs {
		node, err := fsGetNode(ctx, app, refID)
		if err != nil || node.IsDirectory {
			continue
		}
		rel := strings.TrimPrefix(strings.TrimSpace(node.SlashPath), "/")
		if rel == "" {
			continue
		}
		src, err := readVNodeText(ctx, app, node.ID)
		if err != nil {
			continue
		}
		lowerName := strings.ToLower(node.Name)
		if strings.Contains(lowerName, "header") && parts.HeaderPath == "" {
			parts.HeaderPath = rel
			parts.HeaderSrc = src
		} else if strings.Contains(lowerName, "footer") && parts.FooterPath == "" {
			parts.FooterPath = rel
			parts.FooterSrc = src
		}
	}
	return parts, nil
}

// ParseIncludeLine parses either a Go template inclusion (`{{ template "path" . }}`)
// or a legacy minijinja include line (`{% include "path" %}`).
func ParseIncludeLine(line string) (string, bool) {
	s := strings.TrimSpace(line)
	if strings.HasPrefix(s, "{{") && strings.HasSuffix(s, "}}") {
		inner := strings.TrimSpace(s[2 : len(s)-2])
		inner = strings.TrimSpace(strings.TrimPrefix(inner, "-"))
		inner = strings.TrimSpace(strings.TrimSuffix(inner, "-"))
		if rest, ok := strings.CutPrefix(inner, "template"); ok && (len(rest) == 0 || rest[0] == ' ' || rest[0] == '\t') {
			rest = strings.TrimSpace(rest)
			if path, ok := cutLeadingQuoted(rest); ok {
				return path, true
			}
		}
	}
	if strings.HasPrefix(s, "{%") && strings.HasSuffix(s, "%}") {
		inner := strings.TrimSpace(s[2 : len(s)-2])
		if rest, ok := strings.CutPrefix(inner, "include"); ok && (len(rest) == 0 || rest[0] == ' ' || rest[0] == '\t') {
			rest = strings.TrimSpace(rest)
			if path, ok := unquoteAny(rest); ok {
				return path, true
			}
		}
	}
	return "", false
}

func cutLeadingQuoted(s string) (string, bool) {
	if len(s) < 2 {
		return "", false
	}
	quote := s[0]
	if quote != '"' && quote != '\'' && quote != '`' {
		return "", false
	}
	end := strings.IndexByte(s[1:], quote)
	if end < 0 {
		return "", false
	}
	val := s[1 : 1+end]
	tail := strings.TrimSpace(s[2+end:])
	if tail != "" && tail != "." {
		return "", false
	}
	return val, true
}

func unquoteAny(s string) (string, bool) {
	if len(s) < 2 {
		return "", false
	}
	if (s[0] == '"' && s[len(s)-1] == '"') || (s[0] == '\'' && s[len(s)-1] == '\'') {
		return s[1 : len(s)-1], true
	}
	return "", false
}

// ExtractPageContent strips leading and trailing template include lines and returns the middle HTML.
func ExtractPageContent(src string) ExtractedPageContent {
	lines := strings.Split(strings.ReplaceAll(src, "\r\n", "\n"), "\n")
	if len(lines) == 0 {
		return ExtractedPageContent{Content: src}
	}

	start := 0
	var leading string
	for start < len(lines) {
		if strings.TrimSpace(lines[start]) == "" {
			start++
			continue
		}
		if p, ok := ParseIncludeLine(lines[start]); ok {
			if leading == "" {
				leading = p
			}
			start++
			continue
		}
		break
	}

	end := len(lines)
	var trailing string
	for end > start {
		if strings.TrimSpace(lines[end-1]) == "" {
			end--
			continue
		}
		if p, ok := ParseIncludeLine(lines[end-1]); ok {
			trailing = p
			end--
			continue
		}
		break
	}

	var content string
	if start >= end {
		content = strings.TrimSpace(src)
	} else {
		content = strings.Join(lines[start:end], "\n")
	}
	return ExtractedPageContent{
		Content:         content,
		LeadingInclude:  leading,
		TrailingInclude: trailing,
	}
}

// BuilderHeaderFragment extracts canvas <head> assets and <body> inner markup from a header partial.
func BuilderHeaderFragment(src string) HeaderFragment {
	lower := strings.ToLower(src)
	headHTML := extractTagInner(src, lower, "<head", "</head>")

	bodyHTML := strings.TrimSpace(src)
	if bodyStart := strings.Index(lower, "<body"); bodyStart >= 0 {
		if gt := strings.IndexByte(lower[bodyStart:], '>'); gt >= 0 {
			bodyPart := src[bodyStart+gt+1:]
			bodyLower := strings.ToLower(bodyPart)
			if closeIdx := strings.LastIndex(bodyLower, "</body>"); closeIdx >= 0 {
				bodyHTML = strings.TrimSpace(bodyPart[:closeIdx])
			} else {
				bodyHTML = strings.TrimSpace(bodyPart)
			}
		}
	}
	return HeaderFragment{
		HeadHTML: headHTML,
		BodyHTML: bodyHTML,
	}
}

// BuilderFooterFragment strips trailing </body> and </html> closers from a footer partial for canvas use.
func BuilderFooterFragment(src string) string {
	s := strings.TrimSpace(src)
	if idx := strings.LastIndex(strings.ToLower(s), "</body>"); idx >= 0 {
		s = strings.TrimRight(s[:idx], " \t\r\n")
	}
	if idx := strings.LastIndex(strings.ToLower(s), "</html>"); idx >= 0 {
		s = strings.TrimRight(s[:idx], " \t\r\n")
	}
	return s
}

func extractTagInner(src, lower, openTag, closeTag string) string {
	start := strings.Index(lower, openTag)
	if start < 0 {
		return ""
	}
	gt := strings.IndexByte(lower[start:], '>')
	if gt < 0 {
		return ""
	}
	innerStart := start + gt + 1
	closeRel := strings.Index(lower[innerStart:], closeTag)
	if closeRel < 0 {
		return ""
	}
	return strings.TrimSpace(src[innerStart : innerStart+closeRel])
}

// ComposePageTemplate rebuilds a page template file with Go template include directives around content.
func ComposePageTemplate(headerInc, content, footerInc string) string {
	var b strings.Builder
	if strings.TrimSpace(headerInc) != "" {
		b.WriteString(`{{ template "`)
		b.WriteString(strings.TrimSpace(headerInc))
		b.WriteString(`" . }}`)
		b.WriteString("\n\n")
	}
	b.WriteString(strings.TrimSpace(content))
	if strings.TrimSpace(footerInc) != "" {
		if b.Len() > 0 && !strings.HasSuffix(b.String(), "\n") {
			b.WriteByte('\n')
		}
		b.WriteByte('\n')
		b.WriteString(`{{ template "`)
		b.WriteString(strings.TrimSpace(footerInc))
		b.WriteString(`" . }}`)
	}
	return b.String()
}

// SplitContentStyles extracts author <style>...</style> blocks from HTML so GrapesJS cannot mangle modern CSS.
// Theme style tags marked with data-lariv-theme are stripped rather than returned as author CSS.
func SplitContentStyles(content string) (string, string) {
	var htmlOut strings.Builder
	htmlOut.Grow(len(content))
	var cssParts []string
	lower := strings.ToLower(content)
	search := 0

	for search < len(content) {
		rel := strings.Index(lower[search:], "<style")
		if rel < 0 {
			htmlOut.WriteString(content[search:])
			break
		}
		start := search + rel
		htmlOut.WriteString(content[search:start])

		afterOpen := start + len("<style")
		gtRel := strings.IndexByte(lower[afterOpen:], '>')
		if gtRel < 0 {
			htmlOut.WriteString(content[start:])
			break
		}
		openTag := lower[start : afterOpen+gtRel+1]
		innerStart := afterOpen + gtRel + 1
		closeRel := strings.Index(lower[innerStart:], "</style>")
		if closeRel < 0 {
			htmlOut.WriteString(content[start:])
			break
		}
		innerEnd := innerStart + closeRel
		end := innerEnd + len("</style>")
		if end < len(content) && content[end] == '\n' {
			end++
		}
		if !strings.Contains(openTag, "data-lariv-theme") {
			if css := strings.TrimSpace(content[innerStart:innerEnd]); css != "" {
				cssParts = append(cssParts, css)
			}
		}
		search = end
	}

	return strings.TrimSpace(htmlOut.String()), strings.Join(cssParts, "\n\n")
}

// MergeContentCSS replaces existing author <style> blocks with a single leading <style> block.
func MergeContentCSS(content, css string) string {
	body, existingCSS := SplitContentStyles(content)
	merged := strings.TrimSpace(css)
	if merged == "" {
		merged = strings.TrimSpace(existingCSS)
	}
	if merged == "" {
		return body
	}
	return "<style>\n" + merged + "\n</style>\n" + body
}
