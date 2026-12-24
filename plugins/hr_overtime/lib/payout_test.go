package lib

import (
	"math"
	"strings"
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

func TestOvertimePayoutSummaryQueryUsesUsersFK(t *testing.T) {
	q, args := buildOvertimePayoutSummaryQuery(42)
	if len(args) != 1 || args[0] != int64(42) {
		t.Fatalf("unexpected args: %v", args)
	}
	for _, forbidden := range []string{"emp.name", "emp.email", "emp.mobile"} {
		if strings.Contains(q, forbidden) {
			t.Fatalf("payout query still references dropped column %q:\n%s", forbidden, q)
		}
	}
	for _, want := range []string{"u.name", "u.email", "LEFT JOIN users.users u ON u.id = e.user_id"} {
		if !strings.Contains(q, want) {
			t.Fatalf("payout query missing %q:\n%s", want, q)
		}
	}
}
