package lib

import (
	"html"
	"strings"
)

func themeHeadHTML(themeID string, theme *Theme) string {
	if themeID == "" || theme == nil {
		return ""
	}
	escapedID := html.EscapeString(themeID)
	var b strings.Builder
	for _, src := range theme.Scripts {
		src = strings.TrimSpace(src)
		if src == "" {
			continue
		}
		b.WriteString(`<script src="`)
		b.WriteString(html.EscapeString(src))
		b.WriteString(`" data-lariv-theme="`)
		b.WriteString(escapedID)
		b.WriteString("\"></script>\n")
	}
	for _, href := range theme.Stylesheets {
		href = strings.TrimSpace(href)
		if href == "" {
			continue
		}
		b.WriteString(`<link rel="stylesheet" href="`)
		b.WriteString(html.EscapeString(href))
		b.WriteString(`" data-lariv-theme="`)
		b.WriteString(escapedID)
		b.WriteString("\">\n")
	}
	css := strings.TrimSpace(theme.CSS)
	if css != "" {
		b.WriteString("<style")
		if strings.TrimSpace(theme.CSSType) != "" {
			b.WriteString(` type="`)
			b.WriteString(html.EscapeString(strings.TrimSpace(theme.CSSType)))
			b.WriteByte('"')
		}
		b.WriteString(` data-lariv-theme="`)
		b.WriteString(escapedID)
		b.WriteString("\">\n")
		b.WriteString(css)
		b.WriteString("\n</style>\n")
	}
	return b.String()
}

func themeBodyJSHTML(themeID string, theme *Theme) string {
	if themeID == "" || theme == nil {
		return ""
	}
	js := strings.TrimSpace(theme.JS)
	if js == "" {
		return ""
	}
	var b strings.Builder
	b.WriteString(`<script data-lariv-theme="`)
	b.WriteString(html.EscapeString(themeID))
	b.WriteString("\">\n")
	b.WriteString(js)
	b.WriteString("\n</script>\n")
	return b.String()
}

func stripLarivThemeAssets(htmlDoc string) string {
	out := htmlDoc
	for {
		lower := strings.ToLower(out)
		if start, end, ok := findTaggedBlock(lower, "<style", "data-lariv-theme", "</style>"); ok {
			out = out[:start] + out[end:]
			continue
		}
		if start, end, ok := findLinkTag(lower, "data-lariv-theme"); ok {
			out = out[:start] + out[end:]
			continue
		}
		if start, end, ok := findScriptTag(lower, "data-lariv-theme"); ok {
			out = out[:start] + out[end:]
			continue
		}
		break
	}
	return out
}

func findTaggedBlock(lower, openTag, marker, closeTag string) (int, int, bool) {
	search := 0
	for {
		rel := strings.Index(lower[search:], openTag)
		if rel < 0 {
			return 0, 0, false
		}
		start := search + rel
		afterOpen := start + len(openTag)
		gt := strings.IndexByte(lower[afterOpen:], '>')
		if gt < 0 {
			return 0, 0, false
		}
		tagEnd := afterOpen + gt + 1
		if strings.Contains(lower[start:tagEnd], marker) {
			if crel := strings.Index(lower[tagEnd:], closeTag); crel >= 0 {
				end := tagEnd + crel + len(closeTag)
				if end < len(lower) && lower[end] == '\n' {
					end++
				}
				return start, end, true
			}
		}
		search = tagEnd
	}
}

func findScriptTag(lower, marker string) (int, int, bool) {
	search := 0
	for {
		rel := strings.Index(lower[search:], "<script")
		if rel < 0 {
			return 0, 0, false
		}
		start := search + rel
		afterOpen := start + len("<script")
		closeRel := strings.Index(lower[afterOpen:], "</script>")
		if closeRel < 0 {
			return 0, 0, false
		}
		end := afterOpen + closeRel + len("</script>")
		gt := strings.IndexByte(lower[afterOpen:], '>')
		if gt < 0 {
			return 0, 0, false
		}
		tagEnd := afterOpen + gt + 1
		limit := min(tagEnd, end)
		if strings.Contains(lower[start:limit], marker) {
			if end < len(lower) && lower[end] == '\n' {
				end++
			}
			return start, end, true
		}
		search = end
	}
}

func findLinkTag(lower, marker string) (int, int, bool) {
	search := 0
	for {
		rel := strings.Index(lower[search:], "<link")
		if rel < 0 {
			return 0, 0, false
		}
		start := search + rel
		afterOpen := start + len("<link")
		gt := strings.IndexByte(lower[afterOpen:], '>')
		if gt < 0 {
			return 0, 0, false
		}
		end := afterOpen + gt + 1
		if strings.Contains(lower[start:end], marker) {
			if end < len(lower) && lower[end] == '\n' {
				end++
			}
			return start, end, true
		}
		search = end
	}
}

// InjectThemeAssets inserts or replaces theme stylesheets, CSS, and JS inside an HTML document.
func InjectThemeAssets(htmlDoc, themeID string, theme *Theme) string {
	cleaned := stripLarivThemeAssets(htmlDoc)
	if theme == nil {
		return cleaned
	}
	headBlock := themeHeadHTML(themeID, theme)
	bodyJS := themeBodyJSHTML(themeID, theme)
	if headBlock == "" && bodyJS == "" {
		return cleaned
	}

	lower := strings.ToLower(cleaned)
	var out string
	if headBlock != "" {
		switch {
		case strings.Contains(lower, "</head>"):
			idx := strings.Index(lower, "</head>")
			out = cleaned[:idx] + headBlock + cleaned[idx:]
		case strings.Contains(lower, "<body"):
			idx := strings.Index(lower, "<body")
			out = cleaned[:idx] + "<head>\n" + headBlock + "</head>\n" + cleaned[idx:]
		case strings.Contains(lower, "<html"):
			out = headBlock + cleaned
		default:
			out = "<!DOCTYPE html>\n<html>\n<head>\n<meta charset=\"utf-8\">\n" + headBlock + "</head>\n<body>\n" + cleaned + "\n</body>\n</html>\n"
		}
	} else {
		out = cleaned
	}

	if bodyJS != "" {
		lowerOut := strings.ToLower(out)
		if idx := strings.LastIndex(lowerOut, "</body>"); idx >= 0 {
			out = out[:idx] + bodyJS + out[idx:]
		} else {
			out += bodyJS
		}
	}
	return out
}
