package lib

import (
	"fmt"
	"strings"
)

// NormalizePrefix normalizes a site URL prefix to "/" or "/book/section".
func NormalizePrefix(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || trimmed == "/" {
		return "/", nil
	}
	var parts []string
	for _, part := range strings.Split(trimmed, "/") {
		if part == "" {
			continue
		}
		if part == "." || part == ".." {
			return "", fmt.Errorf("invalid url prefix %q", raw)
		}
		parts = append(parts, part)
	}
	if len(parts) == 0 {
		return "/", nil
	}
	return "/" + strings.Join(parts, "/"), nil
}

// BookFileURL returns the public URL path for a file relative to the book output root.
func BookFileURL(prefix, relative string) string {
	rel := strings.Trim(relative, "/")
	if prefix == "/" {
		return "/" + rel
	}
	return prefix + "/" + rel
}

// SiteURL returns the trailing-slash site-url passed to the book builder.
func SiteURL(prefix string) string {
	if prefix == "/" {
		return "/"
	}
	return prefix + "/"
}

// RouteUnderPrefix reports whether path is prefix itself or nested beneath it.
func RouteUnderPrefix(prefix, p string) bool {
	if prefix == "/" {
		return strings.HasPrefix(p, "/")
	}
	return p == prefix || strings.HasPrefix(p, prefix+"/")
}

// EntryRedirectHTML returns an HTML document redirecting /book to /book/index.html
// so relative links inside the book resolve beneath the prefix directory.
func EntryRedirectHTML(indexURL string) string {
	attr := strings.NewReplacer("&", "&amp;", `"`, "&quot;", "<", "&lt;").Replace(indexURL)
	js := `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`, "\r", `\r`).Replace(indexURL) + `"`
	return `<!DOCTYPE html><html><head><meta charset="utf-8"><title>Redirect</title>` +
		`<meta http-equiv="refresh" content="0;url=` + attr + `">` +
		`<link rel="canonical" href="` + attr + `">` +
		`<script>location.replace(` + js + `)</script></head><body></body></html>`
}
