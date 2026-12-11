package lib

import (
	"math"
	"testing"
	"time"
)

func TestComputeHourlyRateFromBaseAndFormatINR(t *testing.T) {
	s21000 := "21000"
	base, rate := ComputeHourlyRateFromBase(&s21000, nil, 8*time.Hour)
	if base != 21000 {
		t.Fatalf("base = %v, want 21000", base)
	}
	wantRate := 21000.0 / (26.0 * 8.0)
	if math.Abs(rate-wantRate) > 1e-6 {
		t.Fatalf("rate = %v, want %v", rate, wantRate)
	}
	if got := FormatINR(121860.65); got != "₹1,21,860.65" {
		t.Fatalf("FormatINR = %q, want ₹1,21,860.65", got)
	}
	if got := FormatINR(60930.33); got != "₹60,930.33" {
		t.Fatalf("FormatINR = %q, want ₹60,930.33", got)
	}
}
