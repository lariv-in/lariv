package lib

import (
	"testing"
	"time"
)

func TestParseAndFormatShiftDuration(t *testing.T) {
	if d, err := parseShiftDuration("   "); err != nil || d != nil {
		t.Fatalf("empty = (%v, %v), want (nil, nil)", d, err)
	}
	if _, err := parseShiftDuration("not-a-duration"); err == nil {
		t.Fatal("expected error for invalid duration")
	}
	if _, err := parseShiftDuration("0s"); err == nil {
		t.Fatal("expected error for zero duration")
	}
	if _, err := parseShiftDuration("-2h"); err == nil {
		t.Fatal("expected error for negative duration")
	}

	cases := []struct {
		in   string
		want time.Duration
		out  string
	}{
		{"8h", 8 * time.Hour, "8h"},
		{"8h30m", 8*time.Hour + 30*time.Minute, "8h30m"},
		{"45m", 45 * time.Minute, "45m"},
		{"90s", 90 * time.Second, "1m30s"},
	}
	for _, tc := range cases {
		d, err := parseShiftDuration(tc.in)
		if err != nil || d == nil {
			t.Fatalf("parseShiftDuration(%q) = (%v, %v)", tc.in, d, err)
		}
		if *d != tc.want {
			t.Fatalf("parseShiftDuration(%q) = %v, want %v", tc.in, *d, tc.want)
		}
		if got := formatShiftDuration(d); got != tc.out {
			t.Fatalf("formatShiftDuration(%v) = %q, want %q", *d, got, tc.out)
		}
	}
	if got := formatShiftDuration(nil); got != "" {
		t.Fatalf("formatShiftDuration(nil) = %q, want empty", got)
	}
}
