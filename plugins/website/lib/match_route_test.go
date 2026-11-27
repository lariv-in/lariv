package lib

import "testing"

func TestNormalizeRoutePath(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"", "/"},
		{"   ", "/"},
		{"/", "/"},
		{"about", "/about"},
		{"/about/", "/about"},
		{"//blog///post-1//", "/blog/post-1"},
		{"/blog/*", "/blog/*"},
	}
	for _, tc := range cases {
		if got := NormalizeRoutePath(tc.in); got != tc.want {
			t.Errorf("NormalizeRoutePath(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestPathToLtree(t *testing.T) {
	if got := PathToLtree("/"); got != "root" {
		t.Fatalf("PathToLtree(/) = %q, want root", got)
	}
	if got := PathToLtree("/a/b-c"); got != "a.b_c" {
		t.Fatalf("PathToLtree(/a/b-c) = %q, want a.b_c", got)
	}
	if !ValidLtreePath("/a/b-c") {
		t.Fatal("expected /a/b-c to produce valid ltree")
	}
	if ValidLtreePath("/blog/*") {
		t.Fatal("expected /blog/* not to be treated as exact ltree")
	}
}

func TestMatchWildcard(t *testing.T) {
	if !MatchWildcard("/blog", "/blog") {
		t.Fatal("expected exact match")
	}
	if !MatchWildcard("*", "/anything/at/all") {
		t.Fatal("expected root wildcard match")
	}
	if !MatchWildcard("/blog/*", "/blog/foo") {
		t.Fatal("expected /blog/* to match /blog/foo")
	}
	if !MatchWildcard("/blog/*", "/blog/foo/bar") {
		t.Fatal("expected trailing * to match multi-segment path")
	}
	if MatchWildcard("/blog/*", "/other/foo") {
		t.Fatal("expected /blog/* not to match /other/foo")
	}
	if !MatchWildcard("/docs/*{slug}", "/docs/intro/install") {
		t.Fatal("expected /docs/*{slug} to match nested doc path")
	}
}
