package lib

import (
	"net/url"
	"testing"
)

func TestPageOfHonorsPageSize(t *testing.T) {
	page, pages := pageOf(url.Values{"page": {"9"}}, 30, 25)
	if page != 2 || pages != 2 {
		t.Fatalf("page=%d pages=%d", page, pages)
	}
	if _, pages := pageOf(url.Values{}, 30, 12); pages != 3 {
		t.Fatalf("pages=%d", pages)
	}
}

func TestPageHrefKeepsNonDefaultPageSize(t *testing.T) {
	if got := pageHref("/fs", "", "", "", 2, 12); got != "/fs?page=2" {
		t.Fatalf("got %q", got)
	}
	if got := pageHref("/fs", "", "", "", 2, 50); got != "/fs?page=2&page_size=50" {
		t.Fatalf("got %q", got)
	}
}
