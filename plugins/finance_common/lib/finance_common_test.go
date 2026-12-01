package lib

import (
	"bytes"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	formula "github.com/lariv-in/lariv/plugins/lariv_formula/lib"
)

func TestFormatVariableLines(t *testing.T) {
	lines := FormatVariableLines(`{"mass":{"value":"1.5","unit":"kg"},"length":{"value":"2","unit":"cm"},"quantity":"3"}`)
	want := []string{"Length: 2 cm", "Mass: 1.5 kg", "Quantity: 3"}
	if len(lines) != len(want) {
		t.Fatalf("got %#v", lines)
	}
	for i := range want {
		if lines[i] != want[i] {
			t.Fatalf("line %d: got %q want %q", i, lines[i], want[i])
		}
	}
	if FormatVariableLines("") != nil || FormatVariableLines("{}") != nil {
		t.Fatal("empty variable values should produce no lines")
	}
}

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

func TestRenderNumberTemplate(t *testing.T) {
	dt := time.Date(2026, time.April, 5, 10, 0, 0, 0, time.UTC)
	data := NewNumberTemplateData(42, dt, "INV")

	cases := []struct {
		name string
		tmpl string
		want string
	}{
		{
			name: "legacy placeholders",
			tmpl: "INV/{{FISCAL_CODE}}/{{POSTED_SEQ}}",
			want: "INV/26-27/42",
		},
		{
			name: "text/template printf",
			tmpl: `INV/{{ .FiscalCode }}/{{ printf "%04d" .Seq }}`,
			want: "INV/26-27/0042",
		},
		{
			name: "text/template pad and date",
			tmpl: `{{ .Kind }}/{{ .Date.Format "2006-01" }}/{{ pad 5 .Seq }}`,
			want: "INV/2026-04/00042",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := ValidateNumberTemplate(tc.tmpl); err != nil {
				t.Fatalf("ValidateNumberTemplate(%q) unexpected error: %v", tc.tmpl, err)
			}
			got, err := RenderNumberTemplate(tc.tmpl, data)
			if err != nil {
				t.Fatalf("RenderNumberTemplate(%q) unexpected error: %v", tc.tmpl, err)
			}
			if got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}

	if err := ValidateNumberTemplate("INV/{{ .UnknownField }}"); err == nil {
		t.Fatal("expected error for unknown template field")
	}
}

func TestParseAndBuildSortHeader(t *testing.T) {
	allowed := map[string]string{
		"id":     "id",
		"number": "number",
		"date":   "datetime",
	}
	key, expr, dir := ParseSort("number:asc", allowed, "id", "desc")
	if key != "number" || expr != "number" || dir != "asc" {
		t.Fatalf("unexpected ParseSort result: %q %q %q", key, expr, dir)
	}
	key, expr, dir = ParseSort("bogus:asc", allowed, "id", "desc")
	if key != "id" || expr != "id" || dir != "desc" {
		t.Fatalf("expected default fallback, got %q %q %q", key, expr, dir)
	}

	req := httptest.NewRequest(http.MethodGet, "/?q=inv&sort=number:asc&page=2", nil)
	h := BuildSortHeader("/dashboard/finance/invoices/posted", req.URL.Query(), "Number", "number", "number", "asc")
	if h.Dir != "asc" || h.Href != "/dashboard/finance/invoices/posted?q=inv&sort=number%3Adesc" {
		t.Fatalf("unexpected SortHeader: %+v", h)
	}
	ph := PageHref("/dashboard/finance/payments", req.URL.Query(), 3)
	if ph != "/dashboard/finance/payments?page=3&q=inv&sort=number%3Aasc" {
		t.Fatalf("unexpected PageHref: %q", ph)
	}
}

func TestRequestValuesQueryMultipart(t *testing.T) {
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	_ = mw.WriteField("q", "INV/26-27")
	_ = mw.WriteField("columns", "number,total")
	_ = mw.Close()

	req := httptest.NewRequest("QUERY", "/dashboard/finance/invoices/posted?sort=number:asc", &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	vals := RequestValues(req)
	if vals.Get("q") != "INV/26-27" || vals.Get("columns") != "number,total" || vals.Get("sort") != "number:asc" {
		t.Fatalf("unexpected RequestValues: %+v", vals)
	}
}

func TestTaxAmount(t *testing.T) {
	base := formula.DecimalFromInt(1000)
	pct := formula.DecimalFromInt(18)
	if got := TaxAmount(base, pct, "levied").String(); got != "180" {
		t.Fatalf("levied = %s, want 180", got)
	}
	if got := TaxAmount(base, pct, "withholding").String(); got != "-180" {
		t.Fatalf("withholding = %s, want -180", got)
	}
}
