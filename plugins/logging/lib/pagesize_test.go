package lib

import "testing"

func TestListHrefKeepsNonDefaultPageSize(t *testing.T) {
	if got := listHref("/logs", "", "", 2, "", 12); got != "/logs?page=2" {
		t.Fatalf("got %q", got)
	}
	if got := listHref("/logs", "", "", 2, "", 50); got != "/logs?page=2&page_size=50" {
		t.Fatalf("got %q", got)
	}
}
