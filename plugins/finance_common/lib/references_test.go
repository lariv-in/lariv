package lib

import (
	"reflect"
	"testing"
)

func TestParseAndMarshalReferencesJSON(t *testing.T) {
	refs, err := ParseReferencesJSON(`[["PO", "123"], ["  ", "  "], [" Docket ", " ABC "]]`)
	if err != nil {
		t.Fatalf("ParseReferencesJSON: %v", err)
	}
	want := [][2]string{{"PO", "123"}, {"Docket", "ABC"}}
	if !reflect.DeepEqual(refs, want) {
		t.Fatalf("got %#v, want %#v", refs, want)
	}
	if got := MarshalReferencesJSON(refs); got != `[["PO","123"],["Docket","ABC"]]` {
		t.Fatalf("MarshalReferencesJSON = %s", got)
	}
	if got := MarshalReferencesJSON(nil); got != "[]" {
		t.Fatalf("MarshalReferencesJSON(nil) = %s, want []", got)
	}
	if got := FormatReferences(refs); got != "PO: 123; Docket: ABC" {
		t.Fatalf("FormatReferences = %q", got)
	}
	if _, err := ParseReferencesJSON(`{"bad": "object"}`); err == nil {
		t.Fatal("expected error for non-tuple JSON object")
	}
}
