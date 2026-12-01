package lib

import "testing"

func TestPageNavHrefKeepsNonDefaultPageSize(t *testing.T) {
	if got := pageNavHref("/r", "", "", 2, "", 12); got != "/r?page=2" {
		t.Fatalf("got %q", got)
	}
	if got := pageNavHref("/r", "", "", 2, "", 25); got != "/r?page=2&page_size=25" {
		t.Fatalf("got %q", got)
	}
}
