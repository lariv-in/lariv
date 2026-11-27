package lib

import (
	"regexp"
	"strings"
)

var (
	multiSlashRE      = regexp.MustCompile(`/{2,}`)
	validLtreeLabelRE = regexp.MustCompile(`^[A-Za-z0-9_]+$`)
)

// NormalizeRoutePath cleans user-entered route paths so matching is consistent.
// Root stays "/", while non-root paths keep a leading slash and strip trailing slashes.
func NormalizeRoutePath(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" || s == "/" {
		return "/"
	}
	if !strings.HasPrefix(s, "/") {
		s = "/" + s
	}
	s = multiSlashRE.ReplaceAllString(s, "/")
	if len(s) > 1 {
		s = strings.TrimRight(s, "/")
	}
	if s == "" {
		return "/"
	}
	return s
}

// PathToLtree converts a route path into an ltree dot-separated path matching Rust path_to_ltree.
func PathToLtree(path string) string {
	trimmed := strings.Trim(strings.TrimSpace(path), "/")
	if trimmed == "" {
		return "root"
	}
	replacer := strings.NewReplacer("/", ".", "-", "_")
	return replacer.Replace(trimmed)
}

// ValidLtreePath reports whether PathToLtree(path) produces a syntactically valid Postgres ltree.
// Wildcard or parameterized paths like "/blog/*" return false because '*' and '{}' are lquery syntax.
func ValidLtreePath(path string) bool {
	lt := PathToLtree(path)
	if lt == "" {
		return false
	}
	for _, seg := range strings.Split(lt, ".") {
		if !validLtreeLabelRE.MatchString(seg) {
			return false
		}
	}
	return true
}

// MatchWildcard matches a route pattern containing optional '*' or '*{...}' segments
// against reqPath, matching the semantics of Rust match_go_wildcard.
func MatchWildcard(pattern, reqPath string) bool {
	pat := strings.Trim(strings.TrimSpace(pattern), "/")
	req := strings.Trim(strings.TrimSpace(reqPath), "/")

	if pat == req || pat == "*" {
		return true
	}

	var pParts, rParts []string
	if pat != "" {
		pParts = strings.Split(pat, "/")
	}
	if req != "" {
		rParts = strings.Split(req, "/")
	}

	if len(pParts) != len(rParts) {
		if len(pParts) > 0 {
			last := pParts[len(pParts)-1]
			if (last == "*" || strings.HasPrefix(last, "*{")) && len(rParts) >= len(pParts)-1 {
				for i, p := range pParts[:len(pParts)-1] {
					if p != "*" && (i >= len(rParts) || rParts[i] != p) {
						return false
					}
				}
				return true
			}
		}
		return false
	}

	for i, p := range pParts {
		if p != "*" && rParts[i] != p {
			return false
		}
	}
	return true
}
