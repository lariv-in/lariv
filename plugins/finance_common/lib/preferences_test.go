package lib

import (
	"reflect"
	"testing"
)

func TestPrefHelpers(t *testing.T) {
	vals := map[string]any{
		"s":    "hello",
		"snil": nil,
		"i":    float64(42),
		"zero": 0,
		"istr": "7",
		"inil": nil,
	}

	if ok, s, err := PrefOptString(vals, "missing"); err != nil || ok || s != "" {
		t.Fatalf("missing string: ok=%v s=%q err=%v", ok, s, err)
	}
	if ok, s, err := PrefOptString(vals, "s"); err != nil || !ok || s != "hello" {
		t.Fatalf("s: ok=%v s=%q err=%v", ok, s, err)
	}
	if ok, s, err := PrefOptString(vals, "snil"); err != nil || !ok || s != "" {
		t.Fatalf("snil: ok=%v s=%q err=%v", ok, s, err)
	}

	if ok, p, err := PrefOptPositiveInt64(vals, "missing"); err != nil || ok || p != nil {
		t.Fatalf("missing int: ok=%v p=%v err=%v", ok, p, err)
	}
	if ok, p, err := PrefOptPositiveInt64(vals, "i"); err != nil || !ok || p == nil || *p != 42 {
		t.Fatalf("i: ok=%v p=%v err=%v", ok, p, err)
	}
	if ok, p, err := PrefOptPositiveInt64(vals, "zero"); err != nil || !ok || p != nil {
		t.Fatalf("zero: ok=%v p=%v err=%v", ok, p, err)
	}
	if ok, p, err := PrefOptPositiveInt64(vals, "istr"); err != nil || !ok || p == nil || *p != 7 {
		t.Fatalf("istr: ok=%v p=%v err=%v", ok, p, err)
	}
	if ok, p, err := PrefOptPositiveInt64(vals, "inil"); err != nil || !ok || p != nil {
		t.Fatalf("inil: ok=%v p=%v err=%v", ok, p, err)
	}
	if _, _, err := PrefOptPositiveInt64(map[string]any{"bad": -5}, "bad"); err == nil {
		t.Fatal("expected error for negative int64")
	}

	refs, err := PrefParseReferences([]any{
		[]any{" PO ", " 123 "},
		map[string]any{"key": "Bill", "value": "B-1"},
		[]any{"", ""},
	})
	if err != nil {
		t.Fatalf("PrefParseReferences: %v", err)
	}
	wantRefs := [][2]string{{"PO", "123"}, {"Bill", "B-1"}}
	if !reflect.DeepEqual(refs, wantRefs) {
		t.Fatalf("refs = %#v, want %#v", refs, wantRefs)
	}

	lines, err := PrefParseTemplateLines([]any{
		map[string]any{"account_id": float64(10), "formula": " amount "},
		map[string]any{"account_id": 11, "formula": "-amount"},
	})
	if err != nil {
		t.Fatalf("PrefParseTemplateLines: %v", err)
	}
	wantLines := []TemplateLineSpec{
		{AccountID: 10, Formula: "amount"},
		{AccountID: 11, Formula: "-amount"},
	}
	if !reflect.DeepEqual(lines, wantLines) {
		t.Fatalf("lines = %#v, want %#v", lines, wantLines)
	}
}
