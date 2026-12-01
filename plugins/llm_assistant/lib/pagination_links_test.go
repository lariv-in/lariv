package lib

import "testing"

func TestListPageHrefKeepsNonDefaultPageSize(t *testing.T) {
	if got := listPageHref("/h", "", "", 2, 12); got != "/h?page=2" {
		t.Fatalf("got %q", got)
	}
	if got := listPageHref("/h", "x", "", 3, 50); got != "/h?page=3&page_size=50&q=x" {
		t.Fatalf("got %q", got)
	}
}
