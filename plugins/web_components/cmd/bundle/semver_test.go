package main

import "testing"

func TestSatisfies(t *testing.T) {
	t.Parallel()
	cases := []struct {
		version string
		spec    string
		want    bool
	}{
		{"1.2.3", "1.2.3", true},
		{"1.2.4", "1.2.3", false},
		{"1.2.3", "^1.2.3", true},
		{"1.9.0", "^1.2.3", true},
		{"2.0.0", "^1.2.3", false},
		{"1.2.2", "^1.2.3", false},
		{"0.2.3", "^0.2.3", true},
		{"0.2.9", "^0.2.3", true},
		{"0.3.0", "^0.2.3", false},
		{"0.0.3", "^0.0.3", true},
		{"0.0.4", "^0.0.3", false},
		{"1.2.9", "~1.2.3", true},
		{"1.3.0", "~1.2.3", false},
		{"1.2.3", ">=1.2.3 <2.0.0", true},
		{"2.0.0", ">=1.2.3 <2.0.0", false},
		{"1.2.3-rc.1", "^1.2.3", false},
		{"2.0.0", "1.2.3 || 2.0.0", true},
		{"1.5.0", "*", true},
	}
	for _, tc := range cases {
		got, err := satisfies(tc.version, tc.spec)
		if err != nil {
			t.Fatalf("satisfies(%q, %q): %v", tc.version, tc.spec, err)
		}
		if got != tc.want {
			t.Fatalf("satisfies(%q, %q) = %v, want %v", tc.version, tc.spec, got, tc.want)
		}
	}
}

func TestHighest(t *testing.T) {
	t.Parallel()
	got, err := highest([]string{"1.2.3", "1.9.0", "2.0.0", "1.10.0-rc.1"}, []string{"^1.2.3"})
	if err != nil {
		t.Fatal(err)
	}
	if got != "1.9.0" {
		t.Fatalf("highest = %s", got)
	}
	got, err = highest([]string{"6.5.0", "6.7.6"}, []string{"6.7.6", "^6.7.0"})
	if err != nil {
		t.Fatal(err)
	}
	if got != "6.7.6" {
		t.Fatalf("pinned highest = %s", got)
	}
}
