package lib

import (
	"encoding/json"
	"strings"
)

// NormalizeReferences trims whitespace on each [key, value] pair, drops completely blank pairs,
// and guarantees a non-nil slice so PostgreSQL jsonb writes [] instead of NULL.
func NormalizeReferences(refs [][2]string) [][2]string {
	out := make([][2]string, 0, len(refs))
	for _, pair := range refs {
		k := strings.TrimSpace(pair[0])
		v := strings.TrimSpace(pair[1])
		if k == "" && v == "" {
			continue
		}
		out = append(out, [2]string{k, v})
	}
	return out
}

// ParseReferencesJSON parses a JSON-encoded [][2]string list from a form submission.
func ParseReferencesJSON(raw string) ([][2]string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return [][2]string{}, nil
	}
	var pairs [][2]string
	if err := json.Unmarshal([]byte(raw), &pairs); err != nil {
		return nil, err
	}
	return NormalizeReferences(pairs), nil
}

// MarshalReferencesJSON encodes refs as a JSON array of [key, value] pairs.
func MarshalReferencesJSON(refs [][2]string) string {
	b, err := json.Marshal(NormalizeReferences(refs))
	if err != nil {
		return "[]"
	}
	return string(b)
}

// FormatReferences formats refs for single-cell table and spreadsheet display.
func FormatReferences(refs [][2]string) string {
	parts := make([]string, 0, len(refs))
	for _, pair := range refs {
		k := strings.TrimSpace(pair[0])
		v := strings.TrimSpace(pair[1])
		switch {
		case k != "" && v != "":
			parts = append(parts, k+": "+v)
		case k != "":
			parts = append(parts, k)
		case v != "":
			parts = append(parts, v)
		}
	}
	return strings.Join(parts, "; ")
}
