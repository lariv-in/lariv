package lib

import (
	"math"
	"strings"
	"testing"
	"time"

	hrsalary "github.com/lariv-in/lariv/plugins/hr_salary/lib"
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

func TestBuildSalaryEvalEnvAndEvaluateHourlyRateExpr(t *testing.T) {
	eval := hrsalary.EvaluateBestEffort(hrsalary.SalaryInput{
		BasicSalary:     20000,
		Gender:          "female",
		SalaryStructure: hrsalary.DefaultKTPLSalaryStructure(),
		HourlySalary:    "gross / 208",
		DailySalary:     "gross / 26",
	})
	env := BuildSalaryEvalEnv(eval, "female", 8*time.Hour)

	// Default expression uses basic_salary / (26 * expected_hours).
	rate, err := EvaluateHourlyRateExpr(DefaultHourlyRateExpression, env)
	if err != nil {
		t.Fatalf("default expr error: %v", err)
	}
	wantDefault := 20000.0 / (26.0 * 8.0)
	if math.Abs(rate-wantDefault) > 1e-6 {
		t.Fatalf("default rate = %v, want %v", rate, wantDefault)
	}

	// Can reference any table row variable (e.g. gross, net_monthly) and helpers.
	netRate, err := EvaluateHourlyRateExpr("net_monthly / (26 * expected_hours)", env)
	if err != nil {
		t.Fatalf("net_monthly expr error: %v", err)
	}
	wantNet := env["net_monthly"].(float64) / (26.0 * 8.0)
	if math.Abs(netRate-wantNet) > 1e-6 {
		t.Fatalf("net_monthly rate = %v, want %v", netRate, wantNet)
	}

	// Can reference hourly_salary / daily_salary directly.
	hrRate, err := EvaluateHourlyRateExpr("hourly_salary", env)
	if err != nil || math.Abs(hrRate-eval.HourlySalary) > 1e-6 {
		t.Fatalf("hourly_salary expr = (%v, %v), want (%v, nil)", hrRate, err, eval.HourlySalary)
	}

	// Gender & math helpers available.
	condRate, err := EvaluateHourlyRateExpr(`gender == "female" ? round(gross / 200) : floor(basic_salary / 200)`, env)
	if err != nil || math.Abs(condRate-math.Round(env["gross"].(float64)/200)) > 1e-6 {
		t.Fatalf("conditional expr = (%v, %v)", condRate, err)
	}

	// Negative result and invalid syntax are rejected.
	if _, err := EvaluateHourlyRateExpr("-10", env); err == nil {
		t.Fatal("expected error for negative rate")
	}
	if err := ValidateHourlyRateExprSyntax("basic_salary / ("); err == nil {
		t.Fatal("expected syntax error")
	}
	if err := ValidateHourlyRateExprSyntax(""); err != nil {
		t.Fatalf("empty expr should be valid, got %v", err)
	}
	if got := ResolveHourlyRateExpression("gross / 208", "net_monthly / 208"); got != "gross / 208" {
		t.Fatalf("ResolveHourlyRateExpression override = %q", got)
	}
	if got := ResolveHourlyRateExpression("", "net_monthly / 208"); got != "net_monthly / 208" {
		t.Fatalf("ResolveHourlyRateExpression default = %q", got)
	}
	if got := ResolveHourlyRateExpression("", ""); got != DefaultHourlyRateExpression {
		t.Fatalf("ResolveHourlyRateExpression fallback = %q", got)
	}
}

func TestOvertimePayoutSummaryQueryUsesUsersFK(t *testing.T) {
	q, args := buildOvertimePayoutSummaryQuery(42)
	if len(args) != 1 || args[0] != int64(42) {
		t.Fatalf("unexpected args: %v", args)
	}
	for _, forbidden := range []string{
		"emp.name", "emp.email", "emp.mobile",
		"emp.base_salary", "emp.net_monthly_salary_before_tax", "emp.hourly_wage",
	} {
		if strings.Contains(q, forbidden) {
			t.Fatalf("payout query still references dropped column %q:\n%s", forbidden, q)
		}
	}
	for _, want := range []string{
		"u.name",
		"u.email",
		"LEFT JOIN users.users u ON u.id = e.user_id",
		"hr_overtime.hr_overtime_user_settings us ON us.user_id = e.user_id",
		"us.hourly_rate_expression",
		"emp.gender",
	} {
		if !strings.Contains(q, want) {
			t.Fatalf("payout query missing %q:\n%s", want, q)
		}
	}
}
