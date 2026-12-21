package lib

import (
	"errors"
	"strings"
	"unicode"

	"github.com/go-git/go-git/v6/plumbing"
)

// ShouldMerge reports whether a git sync should merge the fetched tree.
// Git Sync merges only when the resolved commit differs from the last successful sync.
// Force Sync always merges.
func ShouldMerge(force bool, lastSynced *string, resolved string) bool {
	if force {
		return true
	}
	if lastSynced == nil || strings.TrimSpace(*lastSynced) == "" {
		return true
	}
	return strings.TrimSpace(*lastSynced) != strings.TrimSpace(resolved)
}

// NormalizeSubpath validates and normalizes a repository-relative directory path.
func NormalizeSubpath(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", nil
	}
	if strings.HasPrefix(trimmed, "/") || strings.ContainsRune(trimmed, '\\') {
		return "", errors.New("subpath must be a relative path")
	}
	var parts []string
	for _, seg := range strings.Split(trimmed, "/") {
		if seg == "" || seg == "." {
			continue
		}
		if seg == ".." {
			return "", errors.New("subpath cannot contain '..'")
		}
		parts = append(parts, seg)
	}
	return strings.Join(parts, "/"), nil
}

// NormalizeIdentifier validates a branch name, tag name, or full commit hex id.
func NormalizeIdentifier(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", errors.New("git identifier is required")
	}
	if isCommitHex(trimmed) && plumbing.IsHash(trimmed) {
		return strings.ToLower(trimmed), nil
	}
	if !isRefName(trimmed) {
		return "", errors.New("git identifier must be a branch, tag, or full commit id")
	}
	return trimmed, nil
}

func isCommitHex(s string) bool {
	if len(s) != 40 && len(s) != 64 {
		return false
	}
	for _, r := range s {
		if !((r >= '0' && r <= '9') || (r >= 'a' && r <= 'f') || (r >= 'A' && r <= 'F')) {
			return false
		}
	}
	return true
}

func isRefName(raw string) bool {
	if strings.HasPrefix(raw, "/") ||
		strings.HasSuffix(raw, "/") ||
		strings.HasSuffix(raw, ".") ||
		strings.ContainsRune(raw, '\\') ||
		strings.Contains(raw, "..") ||
		strings.Contains(raw, "//") ||
		strings.Contains(raw, "@{") {
		return false
	}
	for _, r := range raw {
		if unicode.IsSpace(r) || r == '~' || r == '^' || r == ':' || r == '?' || r == '*' || r == '[' {
			return false
		}
	}
	for _, part := range strings.Split(raw, "/") {
		if part == "" || strings.HasPrefix(part, ".") || strings.HasSuffix(part, ".lock") {
			return false
		}
	}
	return true
}
