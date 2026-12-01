package lib

import (
	"strings"
	"testing"
)

func TestPageURLCarriesNonDefaultPageSize(t *testing.T) {
	if u := pageURL("/hr/people", "employees", "", "", 2, 50); !strings.Contains(u, "page_size=50") {
		t.Fatalf("url %q should carry page_size=50", u)
	}
	if u := pageURL("/hr/people", "employees", "", "", 2, 12); strings.Contains(u, "page_size") {
		t.Fatalf("url %q should omit the default page_size", u)
	}
}
