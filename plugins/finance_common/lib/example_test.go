package lib_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"time"

	fc "github.com/lariv-in/lariv/plugins/finance_common/lib"
	formula "github.com/lariv-in/lariv/plugins/lariv_formula/lib"
)

func ExampleGetPlugin() {
	p := fc.GetPlugin()
	fmt.Println("name:", p.Name)
	fmt.Println("version:", p.Version)
	fmt.Println("fingerprint:", p.Fingerprint)
	fmt.Println("dependencies:", len(p.Dependencies))
	fmt.Println("phases:", len(p.Provide), len(p.Register))

	// Output:
	// name: lariv.finance_common
	// version: v0.0.1
	// fingerprint: ee01dd85-c7c4-4c79-b5a7-f9ad95c15ad9
	// dependencies: 1
	// phases: 0 0
}

func ExampleFiscalYearForTime() {
	before := fc.FiscalYearForTime(time.Date(2026, time.March, 31, 23, 59, 0, 0, time.UTC))
	after := fc.FiscalYearForTime(time.Date(2026, time.April, 1, 0, 0, 0, 0, time.UTC))
	start, end := after.DatetimeRange()
	fmt.Println("mar31:", before.Code, before.Label)
	fmt.Println("apr01:", after.Code, after.Label)
	fmt.Println("range:", start.Format(time.RFC3339), end.Format(time.RFC3339))

	// Output:
	// mar31: 25-26 FY 2025-26
	// apr01: 26-27 FY 2026-27
	// range: 2026-04-01T00:00:00Z 2027-04-01T00:00:00Z
}

func ExampleEnvironmentFromRequest() {
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.AddCookie(&http.Cookie{
		Name:  "environment",
		Value: `%7B%22other%22%3Atrue%2C%22fy%22%3A%222024%22%2C%22all%22%3A%22%22%7D`,
	})
	env := fc.EnvironmentFromRequest(req)
	fy := env.ResolveFiscalYear("fy")
	all := env.ResolveFiscalYear("all")
	fmt.Println("fy:", fy.Label, "all:", all)

	// Output:
	// fy: FY 2024-25 all: <nil>
}

func ExampleRenderNumberTemplate() {
	dt := time.Date(2026, time.April, 5, 10, 0, 0, 0, time.UTC)
	data := fc.NewNumberTemplateData(42, dt, "INV")
	legacy, _ := fc.RenderNumberTemplate("INV/{{FISCAL_CODE}}/{{POSTED_SEQ}}", data)
	modern, _ := fc.RenderNumberTemplate(`{{ .Kind }}/{{ .FiscalCode }}/{{ pad 4 .Seq }}`, data)
	fmt.Println("legacy:", legacy)
	fmt.Println("modern:", modern)

	// Output:
	// legacy: INV/26-27/42
	// modern: INV/26-27/0042
}

func ExampleEvaluateTemplateLines() {
	schema := formula.VariableSchema{
		"base": {Type: formula.TypeDecimal, AcceptedUnit: "None"},
		"rate": {Type: formula.TypePercent, AcceptedUnit: "%"},
	}
	lines, _ := fc.ParseTemplateLines(`[{"account_id":1,"formula":"base * rate / 100"},{"account_id":2,"formula":"-base * rate / 100"}]`)
	vals := formula.VariableValues{
		"base": {Kind: formula.TypeDecimal, Value: formula.DecimalFromInt(1000), Unit: "None"},
		"rate": {Kind: formula.TypePercent, Value: formula.DecimalFromInt(18), Unit: "%"},
	}
	eval, err := fc.EvaluateTemplateLines(lines, schema, vals, true)
	fmt.Println("err:", err, "lines:", len(eval))
	for _, l := range eval {
		fmt.Printf("account=%d amount=%s\n", l.AccountID, l.Amount)
	}

	// Output:
	// err: <nil> lines: 2
	// account=1 amount=180
	// account=2 amount=-180
}

func ExampleParseReferencesJSON() {
	refs, _ := fc.ParseReferencesJSON(`[["PO", " 123 "], ["", ""], ["Docket", "ABC"]]`)
	fmt.Println("display:", fc.FormatReferences(refs))
	fmt.Println("json:", fc.MarshalReferencesJSON(refs))

	// Output:
	// display: PO: 123; Docket: ABC
	// json: [["PO","123"],["Docket","ABC"]]
}

func ExampleTaxAmount() {
	base := formula.DecimalFromInt(1000)
	pct := formula.DecimalFromInt(18)
	fmt.Println("levied:", fc.TaxAmount(base, pct, "levied"))
	fmt.Println("withholding:", fc.TaxAmount(base, pct, "withholding"))

	// Output:
	// levied: 180
	// withholding: -180
}

func ExampleRenderTypstTemplate() {
	data, _ := fc.TemplateData(struct {
		ID             int64  `json:"ID"`
		Customer       string `json:"Customer"`
		CurrencySymbol string `json:"CurrencySymbol"`
	}{ID: 7, Customer: "a@b.com", CurrencySymbol: "$"})
	fc.SanitizeCurrencySymbol(data)
	out, err := fc.RenderTypstTemplate(
		"sample",
		`#{{ .ID }} {{ typst .Customer }} {{ .CurrencySymbol }} ({{ num2wordsRupees 105 }})`,
		data,
		fc.PDFFuncs(fc.PDFFuncOptions{}),
	)
	fmt.Println("err:", err)
	fmt.Println("out:", out)

	// Output:
	// err: <nil>
	// out: #7 a\@b.com \$ (Rupees One Hundred Five Only)
}
