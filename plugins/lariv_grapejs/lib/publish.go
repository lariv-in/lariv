package lib

import (
	"encoding/json"
	"html"
	"strings"
)

// BuildPublishedHTML wraps fragment HTML and CSS into a full HTML document.
func BuildPublishedHTML(htmlBody, css string) string {
	htmlBody = strings.TrimSpace(htmlBody)
	css = strings.TrimSpace(css)
	var styleBlock string
	if css != "" {
		styleBlock = "<style>\n" + css + "\n</style>\n"
	}
	lower := strings.ToLower(htmlBody)
	if strings.Contains(lower, "<html") {
		if idx := strings.Index(lower, "</head>"); idx >= 0 {
			return htmlBody[:idx] + styleBlock + htmlBody[idx:]
		}
		if idx := strings.Index(lower, "<body"); idx >= 0 {
			return htmlBody[:idx] + "<head>\n" + styleBlock + "</head>\n" + htmlBody[idx:]
		}
		return styleBlock + htmlBody
	}
	return "<!DOCTYPE html>\n<html>\n<head>\n<meta charset=\"utf-8\">\n" + styleBlock + "</head>\n<body>\n" + htmlBody + "\n</body>\n</html>\n"
}

// BuildPublishedHTMLWithTheme assembles published HTML and injects theme assets.
func BuildPublishedHTMLWithTheme(htmlBody, css, themeID string, theme *Theme) string {
	return InjectThemeAssets(BuildPublishedHTML(htmlBody, css), themeID, theme)
}

// FinalizePublishedHTML assembles published HTML, injects theme assets, and ensures DotLottie script.
func FinalizePublishedHTML(htmlBody, css, themeID string, theme *Theme) string {
	return InjectDotLottieScript(BuildPublishedHTMLWithTheme(htmlBody, css, themeID, theme))
}

// FixNavbarLogos ensures navbar logo <img> src/alt and link lists match data-* attrs on <nav>.
func FixNavbarLogos(htmlDoc string) string {
	var out strings.Builder
	out.Grow(len(htmlDoc))
	rest := htmlDoc
	for {
		start := strings.Index(rest, "<nav")
		if start < 0 {
			out.WriteString(rest)
			break
		}
		out.WriteString(rest[:start])
		navStart := rest[start:]
		endRel := strings.Index(navStart, "</nav>")
		var navBlock string
		var closeLen int
		if endRel >= 0 {
			navBlock = navStart[:endRel]
			closeLen = len("</nav>")
		} else {
			navBlock = navStart
		}
		out.WriteString(fixOneNavbar(navBlock))
		if closeLen > 0 {
			out.WriteString("</nav>")
		}
		rest = navStart[len(navBlock)+closeLen:]
	}
	return out.String()
}

func fixOneNavbar(nav string) string {
	out := nav
	if logo, ok := extractAttrValue(nav, "data-logo-src"); ok && logo != "" {
		alt, ok := extractAttrValue(nav, "data-logo-alt")
		if !ok || alt == "" {
			alt = "Logo"
		}
		if start, end, found := findNavbarLogoImg(out); found {
			fixedImg := buildNavbarLogoImg(out[start:end], logo, alt)
			out = out[:start] + fixedImg + out[end:]
		}
	}
	if linksJSON, ok := extractAttrValue(nav, "data-nav-links"); ok {
		if linksHTML, ok := navLinksHTML(linksJSON); ok {
			out = replaceNavListInner(out, "gjs-navbar-links", linksHTML)
			out = replaceNavListInner(out, "gjs-navbar-mobile-links", linksHTML)
		}
	}
	return out
}

func navLinksHTML(raw string) (string, bool) {
	var items []struct {
		Title string `json:"title"`
		Path  string `json:"path"`
	}
	if err := json.Unmarshal([]byte(raw), &items); err != nil {
		return "", false
	}
	var b strings.Builder
	for _, item := range items {
		title := strings.TrimSpace(item.Title)
		path := strings.TrimSpace(item.Path)
		if title == "" && path == "" {
			continue
		}
		if title == "" {
			title = "Link"
		}
		if path == "" {
			path = "#"
		}
		b.WriteString(`<li><a class="nav-link" href="`)
		b.WriteString(escapeHTMLAttr(path))
		b.WriteString(`">`)
		b.WriteString(escapeHTMLText(title))
		b.WriteString("</a></li>")
	}
	return b.String(), true
}

func replaceNavListInner(nav, classToken, inner string) string {
	searchFrom := 0
	for {
		ulRel := strings.Index(nav[searchFrom:], "<ul")
		if ulRel < 0 {
			return nav
		}
		start := searchFrom + ulRel
		gt := strings.IndexByte(nav[start:], '>')
		if gt < 0 {
			return nav
		}
		tagEnd := start + gt + 1
		tag := nav[start:tagEnd]
		if strings.Contains(tag, classToken) {
			closeRel := strings.Index(nav[tagEnd:], "</ul>")
			if closeRel < 0 {
				return nav
			}
			closePos := tagEnd + closeRel
			return nav[:tagEnd] + inner + nav[closePos:]
		}
		searchFrom = tagEnd
	}
}

func findNavbarLogoImg(nav string) (int, int, bool) {
	searchFrom := 0
	for {
		imgRel := strings.Index(nav[searchFrom:], "<img")
		if imgRel < 0 {
			return 0, 0, false
		}
		start := searchFrom + imgRel
		gt := strings.IndexByte(nav[start:], '>')
		if gt < 0 {
			return 0, 0, false
		}
		tagEnd := start + gt + 1
		if strings.Contains(nav[start:tagEnd], "gjs-navbar-logo") {
			return start, tagEnd, true
		}
		searchFrom = tagEnd
	}
}

func buildNavbarLogoImg(oldTag, src, alt string) string {
	class, ok := extractAttrValue(oldTag, "class")
	if !ok || class == "" {
		class = "gjs-navbar-logo h-12 w-auto max-w-[10rem] object-contain"
	}
	id, hasID := extractAttrValue(oldTag, "id")
	var b strings.Builder
	b.WriteString(`<img alt="`)
	b.WriteString(escapeHTMLAttr(alt))
	b.WriteString(`" data-gjs-type="p_website.navbar-logo" class="`)
	b.WriteString(escapeHTMLAttr(class))
	b.WriteString(`" src="`)
	b.WriteString(escapeHTMLAttr(src))
	b.WriteByte('"')
	if hasID {
		b.WriteString(` id="`)
		b.WriteString(escapeHTMLAttr(id))
		b.WriteByte('"')
	}
	b.WriteByte('>')
	return b.String()
}

func extractAttrValue(tag, name string) (string, bool) {
	dq := name + `="`
	sq := name + `='`
	if start := strings.Index(tag, dq); start >= 0 {
		valStart := start + len(dq)
		end := strings.IndexByte(tag[valStart:], '"')
		if end < 0 {
			return "", false
		}
		return html.UnescapeString(tag[valStart : valStart+end]), true
	}
	if start := strings.Index(tag, sq); start >= 0 {
		valStart := start + len(sq)
		end := strings.IndexByte(tag[valStart:], '\'')
		if end < 0 {
			return "", false
		}
		return html.UnescapeString(tag[valStart : valStart+end]), true
	}
	return "", false
}

func escapeHTMLAttr(value string) string {
	r := strings.NewReplacer("&", "&amp;", `"`, "&quot;", "<", "&lt;")
	return r.Replace(value)
}

func escapeHTMLText(value string) string {
	r := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;")
	return r.Replace(value)
}
