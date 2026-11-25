package lib

import (
	"errors"
	"strings"
	"testing"
)

func TestSanitizeName(t *testing.T) {
	cases := map[string]string{
		"  notes.txt  ":   "notes.txt",
		"a/b/c.txt":       "c.txt",
		`a\b\c.txt`:       "c.txt",
		"/":               "",
		".":               "",
		"..":              "",
		"":                "",
		"name with space": "name with space",
	}
	for input, want := range cases {
		if got := SanitizeName(input); got != want {
			t.Errorf("SanitizeName(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestEncodeLabelVectors(t *testing.T) {
	cases := map[string]string{
		"report final.pdf": "report_20final_2epdf",
		"naïve":            "na_c3_afve",
		"a_b":              "a_5fb",
		"名前":               "_e5_90_8d_e5_89_8d",
		"-x":               "_2dx",
		".hidden":          "_2ehidden",
		"Report2026":       "Report2026",
	}
	for name, want := range cases {
		label, err := EncodeLabel(name)
		if err != nil {
			t.Fatalf("EncodeLabel(%q): %v", name, err)
		}
		if label != want {
			t.Errorf("EncodeLabel(%q) = %q, want %q", name, label, want)
		}
		if !isLabelOnly(label) {
			t.Errorf("EncodeLabel(%q) = %q contains bytes outside the ltree alphabet", name, label)
		}
		back, err := DecodeLabel(label)
		if err != nil {
			t.Fatalf("DecodeLabel(%q): %v", label, err)
		}
		if back != name {
			t.Errorf("round trip %q -> %q -> %q", name, label, back)
		}
	}
}

func TestEncodeLabelLengthLimit(t *testing.T) {
	if _, err := EncodeLabel(strings.Repeat("a", MaxLabelLength)); err != nil {
		t.Fatalf("a name of %d letters should fit: %v", MaxLabelLength, err)
	}
	_, err := EncodeLabel(strings.Repeat("!", 100))
	var validation ValidationError
	if !errors.As(err, &validation) {
		t.Fatalf("100 symbols encode to 300 characters and should fail with a ValidationError, got %v", err)
	}
}

func TestEncodeLabelRejectsEmptyAndInvalidUTF8(t *testing.T) {
	if _, err := EncodeLabel(""); err == nil {
		t.Error("empty name should fail")
	}
	if _, err := EncodeLabel("bad\xff"); err == nil {
		t.Error("invalid UTF-8 should fail")
	}
}

func TestDecodeLabelRejectsBadInput(t *testing.T) {
	for _, label := range []string{"a-b", "a_zz", "a_5", "a b"} {
		if _, err := DecodeLabel(label); err == nil {
			t.Errorf("DecodeLabel(%q) should fail", label)
		}
	}
}

func TestNodeNameDecodesLastLabel(t *testing.T) {
	n := Node{Path: "docs.report_20final_2epdf"}
	if got := n.Name(); got != "report final.pdf" {
		t.Fatalf("Name() = %q", got)
	}
	if got := n.Depth(); got != 2 {
		t.Fatalf("Depth() = %d, want 2", got)
	}
	if got := ParentPath(n.Path); got != "docs" {
		t.Fatalf("ParentPath() = %q", got)
	}
	if got := ParentPath("root"); got != "" {
		t.Fatalf("ParentPath of a root node = %q", got)
	}
}

// isLabelOnly reports whether every byte is in the ltree label alphabet: letters, digits, and "_".
func isLabelOnly(label string) bool {
	for i := 0; i < len(label); i++ {
		if !isLabelByte(label[i]) && label[i] != '_' {
			return false
		}
	}
	return true
}
