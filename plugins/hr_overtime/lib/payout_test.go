package lib

import (
	"math"
	"strings"
	"testing"
	"time"
)

func TestComputeHourlyRateFromBase(t *testing.T) {
	s21000 := "21000"
	base, rate := ComputeHourlyRateFromBase(&s21000, nil, 8*time.Hour)
	if base != 21000 {
		t.Fatalf("base = %v, want 21000", base)
	}
	wantRate := 21000.0 / (26.0 * 8.0)
	if math.Abs(rate-wantRate) > 1e-6 {
		t.Fatalf("rate = %v, want %v", rate, wantRate)
	}
}

func TestComputeHourlyRateForBasis(t *testing.T) {
	baseSal := "26000"
	netSal := "20800"
	hourly := "150"

	sal, rate := ComputeHourlyRateForBasis(SalaryBasisBase, &baseSal, &netSal, &hourly, 8*time.Hour)
	if sal != 26000 || math.Abs(rate-125.0) > 1e-6 {
		t.Fatalf("base basis = (%v, %v), want (26000, 125)", sal, rate)
	}

	sal, rate = ComputeHourlyRateForBasis(SalaryBasisNetBeforeTax, &baseSal, &netSal, &hourly, 8*time.Hour)
	if sal != 20800 || math.Abs(rate-100.0) > 1e-6 {
		t.Fatalf("net basis = (%v, %v), want (20800, 100)", sal, rate)
	}

	// When selected net salary is unset, falls back to hourly_wage rather than silently using base_salary.
	sal, rate = ComputeHourlyRateForBasis(SalaryBasisNetBeforeTax, &baseSal, nil, &hourly, 8*time.Hour)
	if sal != 0 || math.Abs(rate-150.0) > 1e-6 {
		t.Fatalf("net basis unset fallback = (%v, %v), want (0, 150)", sal, rate)
	}

	// Empty/unknown basis defaults to base_salary.
	sal, rate = ComputeHourlyRateForBasis("", &baseSal, &netSal, &hourly, 8*time.Hour)
	if sal != 26000 || math.Abs(rate-125.0) > 1e-6 {
		t.Fatalf("default basis = (%v, %v), want (26000, 125)", sal, rate)
	}
}

func TestSalaryBasisHelpers(t *testing.T) {
	if got := ToggleSalaryBasis(SalaryBasisBase); got != SalaryBasisNetBeforeTax {
		t.Fatalf("ToggleSalaryBasis(base) = %q", got)
	}
	if got := ToggleSalaryBasis(SalaryBasisNetBeforeTax); got != SalaryBasisBase {
		t.Fatalf("ToggleSalaryBasis(net) = %q", got)
	}
	if got, err := ParseSalaryBasis(SalaryBasisBase); err != nil || got != SalaryBasisBase {
		t.Fatalf("ParseSalaryBasis(base) = (%q, %v)", got, err)
	}
	if got, err := ParseSalaryBasis(SalaryBasisNetBeforeTax); err != nil || got != SalaryBasisNetBeforeTax {
		t.Fatalf("ParseSalaryBasis(net) = (%q, %v)", got, err)
	}
	if _, err := ParseSalaryBasis("other"); err == nil {
		t.Fatal("expected error for invalid salary_basis")
	}
	if got := SalaryBasisLabel(SalaryBasisNetBeforeTax); got != "Net Monthly Salary Before Tax" {
		t.Fatalf("SalaryBasisLabel(net) = %q", got)
	}
	if got := SalaryBasisShortLabel(SalaryBasisNetBeforeTax); got != "Net Before Tax" {
		t.Fatalf("SalaryBasisShortLabel(net) = %q", got)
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
	for _, want := range []string{
		"u.name",
		"u.email",
		"LEFT JOIN users.users u ON u.id = e.user_id",
		"emp.net_monthly_salary_before_tax",
		"hr_overtime.hr_overtime_user_settings us ON us.user_id = e.user_id",
		"us.salary_basis",
	} {
		if !strings.Contains(q, want) {
			t.Fatalf("payout query missing %q:\n%s", want, q)
		}
	}
}
