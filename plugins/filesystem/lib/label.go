package lib

import (
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"
)

// MaxLabelLength is the ltree label limit in Postgres. An encoded name must fit in one label.
const MaxLabelLength = 256

// SanitizeName mirrors the Rust sanitize_node_name: trim, keep the last non-empty path
// segment (so "/" and "\" are stripped), and reject "." and "..".
func SanitizeName(name string) string {
	parts := strings.FieldsFunc(strings.TrimSpace(name), func(r rune) bool {
		return r == '/' || r == '\\'
	})
	if len(parts) == 0 {
		return ""
	}
	candidate := parts[len(parts)-1]
	if candidate == "." || candidate == ".." {
		return ""
	}
	return candidate
}

// EncodeLabel turns a node name into one ltree label. Letters and digits pass through.
// Every other byte becomes "_" plus two lowercase hex digits, so "_" itself becomes "_5f".
// Example: "report final.pdf" becomes "report_20final_2epdf".
func EncodeLabel(name string) (string, error) {
	if name == "" {
		return "", validationf("name is required")
	}
	if !utf8.ValidString(name) {
		return "", validationf("name must be valid UTF-8")
	}
	var b strings.Builder
	for i := 0; i < len(name); i++ {
		c := name[i]
		if isLabelByte(c) {
			b.WriteByte(c)
			continue
		}
		fmt.Fprintf(&b, "_%02x", c)
	}
	label := b.String()
	if len(label) > MaxLabelLength {
		return "", validationf("name is too long: it encodes to %d characters, the limit is %d", len(label), MaxLabelLength)
	}
	return label, nil
}

// DecodeLabel reverses EncodeLabel. It must agree with the SQL function decode_label.
func DecodeLabel(label string) (string, error) {
	out := make([]byte, 0, len(label))
	for i := 0; i < len(label); {
		c := label[i]
		switch {
		case c == '_':
			if i+3 > len(label) {
				return "", fmt.Errorf("label %q ends inside an escape", label)
			}
			value, err := strconv.ParseUint(label[i+1:i+3], 16, 8)
			if err != nil {
				return "", fmt.Errorf("label %q has a bad escape: %w", label, err)
			}
			out = append(out, byte(value))
			i += 3
		case isLabelByte(c):
			out = append(out, c)
			i++
		default:
			return "", fmt.Errorf("label %q has byte %q outside the label alphabet", label, c)
		}
	}
	if !utf8.Valid(out) {
		return "", fmt.Errorf("label %q does not decode to UTF-8", label)
	}
	return string(out), nil
}

// LastLabel returns the final label of an ltree path.
func LastLabel(path string) string {
	return path[strings.LastIndexByte(path, '.')+1:]
}

// JoinPath appends one encoded label to a parent path. An empty parent yields a root path.
func JoinPath(parent, label string) string {
	if parent == "" {
		return label
	}
	return parent + "." + label
}

func isLabelByte(c byte) bool {
	return c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}
