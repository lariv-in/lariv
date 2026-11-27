package lib

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	formula "github.com/lariv-in/lariv/plugins/lariv_formula/lib"
)

func TestFiscalYearBoundsAndRange(t *testing.T) {
	if ValidStartYear(9999999) {
		t.Fatal("expected out-of-range year to be invalid")
	}
	fy := FiscalYearFromStart(2025)
	if fy.Code != "25-26" || fy.Label != "FY 2025-26" {
		t.Fatalf("unexpected FiscalYear: %+v", fy)
	}
	start, end := fy.DatetimeRange()
	if start != time.Date(2025, 4, 1, 0, 0, 0, 0, time.UTC) || end != time.Date(2026, 4, 1, 0, 0, 0, 0, time.UTC) {
		t.Fatalf("unexpected range: %v .. %v", start, end)
	}
}

func TestEnvironmentCookieWithNonStringKeys(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.AddCookie(&http.Cookie{
		Name:  "environment",
		Value: `%7B%22other%22%3Atrue%2C%22finance_accounts_fiscal_year%22%3A%222024%22%7D`,
	})
	env := EnvironmentFromRequest(req)
	fy := env.ResolveFiscalYear("finance_accounts_fiscal_year")
	if fy == nil || fy.StartYear != 2024 {
		t.Fatalf("got %+v, want 2024", fy)
	}
}

func TestEvaluateTemplateLinesBalanced(t *testing.T) {
	schema := formula.VariableSchema{
		"base":       {Type: formula.TypeDecimal, AcceptedUnit: "None"},
		"percentage": {Type: formula.TypePercent, AcceptedUnit: "%"},
	}
	lines := []TemplateLineSpec{
		{AccountID: 1, Formula: "base * percentage / 100"},
		{AccountID: 2, Formula: "-base * percentage / 100"},
	}
	vals := formula.VariableValues{
		"base":       {Kind: formula.TypeDecimal, Value: formula.DecimalFromInt(1000), Unit: "None"},
		"percentage": {Kind: formula.TypePercent, Value: formula.DecimalFromInt(18), Unit: "%"},
	}
	eval, err := EvaluateTemplateLines(lines, schema, vals, true)
	if err != nil {
		t.Fatalf("EvaluateTemplateLines failed: %v", err)
	}
	if len(eval) != 2 || eval[0].Amount.String() != "180" || eval[1].Amount.String() != "-180" {
		t.Fatalf("unexpected evaluated lines: %+v", eval)
	}
}
