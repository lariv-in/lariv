package lib

import "strings"

// TitleToFormSlug derives a URL path segment from a title (lowercase, hyphen-separated,
// ASCII letters and digits only; max 160 chars). Empty input becomes "form".
func TitleToFormSlug(title string) string {
	lower := strings.ToLower(strings.TrimSpace(title))
	var b strings.Builder
	lastHyphen := false
	for _, r := range lower {
		switch {
		case (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9'):
			b.WriteRune(r)
			lastHyphen = false
		case r == ' ' || r == '-' || r == '.' || r == '_':
			if b.Len() > 0 && !lastHyphen {
				b.WriteByte('-')
				lastHyphen = true
			}
		}
	}
	s := strings.Trim(b.String(), "-")
	if s == "" {
		return "form"
	}
	if len(s) > 160 {
		s = strings.TrimRight(s[:160], "-")
		if s == "" {
			return "form"
		}
	}
	return s
}

// ResolveBlogSlug canonicalizes a blog slug: blank derives from title (or "blog"), else slugifies.
func ResolveBlogSlug(title, slug string) string {
	s := strings.TrimSpace(slug)
	if s == "" {
		t := strings.TrimSpace(title)
		if t == "" {
			return "blog"
		}
		return TitleToFormSlug(t)
	}
	return TitleToFormSlug(s)
}
