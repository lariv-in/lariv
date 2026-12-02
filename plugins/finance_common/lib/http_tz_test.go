package lib

import (
	"testing"
	"time"
)

func TestDatetimeLocalRoundTripInUserLocation(t *testing.T) {
	ny, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	// 2026-06-15 14:30:00 UTC == 2026-06-15 10:30 EDT in America/New_York.
	orig := time.Date(2026, 6, 15, 14, 30, 0, 0, time.UTC)
	formatted := FormatDatetimeLocal(orig, ny)
	if formatted != "2026-06-15T10:30" {
		t.Fatalf("FormatDatetimeLocal = %q, want %q", formatted, "2026-06-15T10:30")
	}
	parsed, err := ParseDatetime(formatted, ny)
	if err != nil {
		t.Fatalf("ParseDatetime error: %v", err)
	}
	if !parsed.Equal(orig) {
		t.Fatalf("round-trip = %s, want %s", parsed.Format(time.RFC3339), orig.Format(time.RFC3339))
	}
}
