package lib

import (
	"net/url"
	"testing"
)

func TestPickerBaseKeepsPickerState(t *testing.T) {
	vals := url.Values{
		"for":     {"tax list"},
		"multi":   {"1"},
		"exclude": {"4"},
		"q":       {"name:x"},
		"page":    {"3"},
	}
	// An unsafe for value is dropped, and unrelated query keys are left to the pager builder.
	if got, want := PickerBase("/pick", vals), "/pick?exclude=4&multi=1"; got != want {
		t.Fatalf("PickerBase = %q, want %q", got, want)
	}
	vals.Set("for", "taxes")
	if got, want := PickerBase("/pick?x=1", vals), "/pick?exclude=4&for=taxes&multi=1&x=1"; got != want {
		t.Fatalf("PickerBase = %q, want %q", got, want)
	}
	if got := PickerBase("/pick", url.Values{}); got != "/pick" {
		t.Fatalf("PickerBase with no state = %q", got)
	}
}
