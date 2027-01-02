package lib

import (
	"math"
	"strings"
	"testing"
)

func evalMap(ev EvaluatedSalary) map[string]EvaluatedRow {
	m := make(map[string]EvaluatedRow)
	for _, sec := range ev.Sections {
		for _, r := range sec.Rows {
			m[r.VariableName] = r
		}
	}
	return m
}

func assertNear(t *testing.T, name string, got, want float64) {
	t.Helper()
	if math.Abs(got-want) > 1e-6 {
		t.Errorf("%s = %v, want %v", name, got, want)
	}
}

func TestKTPLDefaultStructure(t *testing.T) {
	t.Run("male basic 15000 (Atul Kushwaha)", func(t *testing.T) {
		ev, err := ValidateAndEvaluate(SalaryInput{
			BasicSalary:     15000,
			Gender:          "male",
			SalaryStructure: DefaultKTPLSalaryStructure(),
			HourlySalary:    "round(gross / (26 * 10))",
			DailySalary:     "hourly_salary * 10",
		})
		if err != nil {
			t.Fatalf("ValidateAndEvaluate failed: %v", err)
		}
		m := evalMap(ev)
		wants := map[string]float64{
			"allowances":          12000,
			"gross":               27000,
			"gross_annual":        324000,
			"wages":               15000,
			"wages_ok":            1,
			"pf_wage":             15000,
			"esi_applicable":      0,
			"er_pf":               1800,
			"eps":                 1250,
			"er_epf_diff":         550,
			"er_edli":             75,
			"er_admin":            75,
			"er_esi":              0,
			"er_statutory":        1950,
			"er_statutory_annual": 23400,
			"annual_total":        0,
			"ctc_month":           28950,
			"ctc_year":            347400,
			"ee_pf":               1800,
			"ee_esi":              0,
			"pt":                  200,
			"pt_feb":              300,
			"pt_year":             2500,
			"net_monthly":         25000,
		}
		for k, w := range wants {
			row, ok := m[k]
			if !ok {
				t.Fatalf("missing row %q", k)
			}
			assertNear(t, k, row.Value, w)
		}
		if !ev.HourlySalarySet || !ev.DailySalarySet {
			t.Fatalf("expected hourly and daily salary to be set")
		}
		assertNear(t, "hourly_salary", ev.HourlySalary, 104)
		assertNear(t, "daily_salary", ev.DailySalary, 1040)

		// Verify currency flags: monetary rows true, rate/flag rows false.
		if !m["gross"].Currency || !m["net_monthly"].Currency || !m["pf_wage_ceiling"].Currency {
			t.Errorf("expected monetary rows to have Currency=true")
		}
		for _, nonCur := range []string{"allowance_rate", "pf_rate", "edli_rate", "pf_admin_rate", "eps_rate", "esi_employee_rate", "esi_employer_rate", "wages_ok", "esi_applicable"} {
			if m[nonCur].Currency {
				t.Errorf("expected %q to have Currency=false", nonCur)
			}
		}
	})

	t.Run("female gross <= 25000 exempt from PT", func(t *testing.T) {
		ev, err := ValidateAndEvaluate(SalaryInput{
			BasicSalary:     12000,
			Gender:          "Female", // verifies case-insensitive normalization
			SalaryStructure: DefaultKTPLSalaryStructure(),
		})
		if err != nil {
			t.Fatalf("ValidateAndEvaluate failed: %v", err)
		}
		m := evalMap(ev)
		assertNear(t, "gross", m["gross"].Value, 21600)
		assertNear(t, "pt", m["pt"].Value, 0)
		assertNear(t, "pt_feb", m["pt_feb"].Value, 0)
		assertNear(t, "pt_year", m["pt_year"].Value, 0)
	})

	t.Run("female gross > 25000 pays PT", func(t *testing.T) {
		ev, err := ValidateAndEvaluate(SalaryInput{
			BasicSalary:     15000,
			Gender:          "female",
			SalaryStructure: DefaultKTPLSalaryStructure(),
		})
		if err != nil {
			t.Fatalf("ValidateAndEvaluate failed: %v", err)
		}
		m := evalMap(ev)
		assertNear(t, "gross", m["gross"].Value, 27000)
		assertNear(t, "pt", m["pt"].Value, 200)
		assertNear(t, "pt_feb", m["pt_feb"].Value, 300)
		assertNear(t, "pt_year", m["pt_year"].Value, 2500)
	})

	t.Run("male ESI applicable (basic 10000)", func(t *testing.T) {
		ev, err := ValidateAndEvaluate(SalaryInput{
			BasicSalary:     10000,
			Gender:          "male",
			SalaryStructure: DefaultKTPLSalaryStructure(),
		})
		if err != nil {
			t.Fatalf("ValidateAndEvaluate failed: %v", err)
		}
		m := evalMap(ev)
		assertNear(t, "gross", m["gross"].Value, 18000)
		assertNear(t, "esi_applicable", m["esi_applicable"].Value, 1)
		assertNear(t, "er_esi", m["er_esi"].Value, 585)
		assertNear(t, "ee_esi", m["ee_esi"].Value, 135)
		assertNear(t, "er_statutory", m["er_statutory"].Value, 1885)
		assertNear(t, "ctc_month", m["ctc_month"].Value, 19885)
		assertNear(t, "net_monthly", m["net_monthly"].Value, 16465)
	})

	t.Run("preferences validation safety (basic 0, gender empty)", func(t *testing.T) {
		if _, err := ValidateAndEvaluate(SalaryInput{
			BasicSalary:     0,
			Gender:          "",
			SalaryStructure: DefaultKTPLSalaryStructure(),
		}); err != nil {
			t.Fatalf("expected preferences validation to succeed: %v", err)
		}
	})
}

func TestBasicSalaryAndGenderReservation(t *testing.T) {
	// First row may reference basic_salary and gender directly.
	ev, err := ValidateAndEvaluate(SalaryInput{
		BasicSalary: 10000,
		Gender:      "female",
		SalaryStructure: []SalarySection{{
			SectionName: "Test",
			Rows: []SalaryRow{
				{Name: "Adjusted", VariableName: "adj", Expression: `gender == "female" ? basic_salary * 1.1 : basic_salary`},
			},
		}},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	assertNear(t, "adj", ev.Sections[0].Rows[0].Value, 11000)

	for _, reserved := range []string{"basic_salary", "gender", "hourly_salary", "daily_salary", "min", "max", "round", "floor", "ceil", "abs"} {
		_, err := ValidateAndEvaluate(SalaryInput{
			SalaryStructure: []SalarySection{{
				SectionName: "Bad",
				Rows:        []SalaryRow{{Name: "Shadow", VariableName: reserved, Expression: "1"}},
			}},
		})
		if err == nil || !strings.Contains(err.Error(), "reserved") {
			t.Errorf("variable_name %q: expected reserved error, got %v", reserved, err)
		}
	}

	for _, bad := range []float64{-1, math.NaN(), math.Inf(1), math.Inf(-1)} {
		if _, err := ValidateAndEvaluate(SalaryInput{BasicSalary: bad}); err == nil {
			t.Errorf("basic_salary=%v: expected error", bad)
		}
	}
}

func TestSequentialAndForwardReferenceValidation(t *testing.T) {
	// Forward reference must fail.
	_, err := ValidateAndEvaluate(SalaryInput{
		SalaryStructure: []SalarySection{{
			SectionName: "S1",
			Rows: []SalaryRow{
				{Name: "First", VariableName: "a", Expression: "b + 1"},
				{Name: "Second", VariableName: "b", Expression: "10"},
			},
		}},
	})
	if err == nil {
		t.Fatal("expected forward reference error")
	}

	// Cross-section sequential reference must pass.
	ev, err := ValidateAndEvaluate(SalaryInput{
		SalaryStructure: []SalarySection{
			{SectionName: "S1", Rows: []SalaryRow{{Name: "A", VariableName: "a", Expression: "100"}}},
			{SectionName: "S2", Rows: []SalaryRow{{Name: "B", VariableName: "b", Expression: "a * 2"}}},
		},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	assertNear(t, "b", ev.Sections[1].Rows[0].Value, 200)
}

func TestHourlyAndDailySalary(t *testing.T) {
	base := []SalarySection{
		{SectionName: "S1", Rows: []SalaryRow{{Name: "Allow", VariableName: "allow", Expression: "basic_salary * 0.5"}}},
		{SectionName: "S2", Rows: []SalaryRow{{Name: "Gross", VariableName: "gross", Expression: "basic_salary + allow"}}},
	}

	// Valid: hourly sees whole table; daily sees whole table + hourly_salary.
	ev, err := ValidateAndEvaluate(SalaryInput{
		BasicSalary:     20000,
		SalaryStructure: base,
		HourlySalary:    "gross / 200",
		DailySalary:     "hourly_salary * 8 + allow * 0",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	assertNear(t, "hourly_salary", ev.HourlySalary, 150)
	assertNear(t, "daily_salary", ev.DailySalary, 1200)

	// Empty hourly and daily are valid.
	if ev, err := ValidateAndEvaluate(SalaryInput{BasicSalary: 1000, SalaryStructure: base}); err != nil {
		t.Fatalf("unexpected error for empty rates: %v", err)
	} else if ev.HourlySalarySet || ev.DailySalarySet {
		t.Fatalf("expected unset hourly/daily flags")
	}

	// hourly referencing daily_salary fails.
	if _, err := ValidateAndEvaluate(SalaryInput{
		BasicSalary:     20000,
		SalaryStructure: base,
		HourlySalary:    "daily_salary / 8",
		DailySalary:     "gross / 25",
	}); err == nil {
		t.Fatal("expected error when hourly_salary references daily_salary")
	}

	// hourly referencing itself fails.
	if _, err := ValidateAndEvaluate(SalaryInput{
		BasicSalary:     20000,
		SalaryStructure: base,
		HourlySalary:    "hourly_salary + 1",
	}); err == nil {
		t.Fatal("expected error when hourly_salary references itself")
	}

	// daily referencing itself fails.
	if _, err := ValidateAndEvaluate(SalaryInput{
		BasicSalary:     20000,
		SalaryStructure: base,
		DailySalary:     "daily_salary + 1",
	}); err == nil {
		t.Fatal("expected error when daily_salary references itself")
	}

	// daily referencing unset hourly_salary fails.
	if _, err := ValidateAndEvaluate(SalaryInput{
		BasicSalary:     20000,
		SalaryStructure: base,
		DailySalary:     "hourly_salary * 8",
	}); err == nil {
		t.Fatal("expected error when daily_salary references unset hourly_salary")
	}
}

func TestValidationEdgeCases(t *testing.T) {
	cases := []struct {
		name string
		in   SalaryInput
	}{
		{
			name: "empty section name",
			in:   SalaryInput{SalaryStructure: []SalarySection{{SectionName: "  "}}},
		},
		{
			name: "empty row name",
			in:   SalaryInput{SalaryStructure: []SalarySection{{SectionName: "S", Rows: []SalaryRow{{VariableName: "x", Expression: "1"}}}}},
		},
		{
			name: "empty variable name",
			in:   SalaryInput{SalaryStructure: []SalarySection{{SectionName: "S", Rows: []SalaryRow{{Name: "X", Expression: "1"}}}}},
		},
		{
			name: "invalid variable name",
			in:   SalaryInput{SalaryStructure: []SalarySection{{SectionName: "S", Rows: []SalaryRow{{Name: "X", VariableName: "1bad", Expression: "1"}}}}},
		},
		{
			name: "duplicate variable across sections",
			in: SalaryInput{SalaryStructure: []SalarySection{
				{SectionName: "S1", Rows: []SalaryRow{{Name: "X", VariableName: "dup", Expression: "1"}}},
				{SectionName: "S2", Rows: []SalaryRow{{Name: "Y", VariableName: "dup", Expression: "2"}}},
			}},
		},
		{
			name: "division by zero",
			in:   SalaryInput{SalaryStructure: []SalarySection{{SectionName: "S", Rows: []SalaryRow{{Name: "X", VariableName: "x", Expression: "1 / 0"}}}}},
		},
		{
			name: "non-numeric result",
			in:   SalaryInput{SalaryStructure: []SalarySection{{SectionName: "S", Rows: []SalaryRow{{Name: "X", VariableName: "x", Expression: `"hello"`}}}}},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := ValidateAndEvaluate(tc.in); err == nil {
				t.Fatalf("expected error for %s", tc.name)
			}
		})
	}
}

func TestEvaluateBestEffort(t *testing.T) {
	ev := EvaluateBestEffort(SalaryInput{
		BasicSalary: 1000,
		SalaryStructure: []SalarySection{{
			SectionName: "S",
			Rows: []SalaryRow{
				{Name: "Bad", VariableName: "bad", Expression: "nope + 1"},
				{Name: "Good", VariableName: "good", Expression: "basic_salary * 2"},
			},
		}},
		HourlySalary: "bad + 1",
		DailySalary:  "good / 25",
	})
	if ev.Sections[0].Rows[0].Error == "" {
		t.Fatal("expected inline error on bad row")
	}
	if ev.Sections[0].Rows[1].Error != "" || ev.Sections[0].Rows[1].Value != 2000 {
		t.Fatalf("expected good row = 2000, got %+v", ev.Sections[0].Rows[1])
	}
	if ev.HourlySalaryError == "" {
		t.Fatal("expected inline error on hourly_salary")
	}
	if ev.DailySalaryError != "" || ev.DailySalary != 80 {
		t.Fatalf("expected daily_salary = 80, got %+v", ev)
	}
}

func TestParseAndMarshalSalaryStructureJSON(t *testing.T) {
	if s, err := ParseSalaryStructureJSON(""); err != nil || len(s) != 0 {
		t.Fatalf("empty parse = %v, %v", s, err)
	}
	if _, err := ParseSalaryStructureJSON("{bad"); err == nil {
		t.Fatal("expected error for invalid JSON")
	}
	raw, err := DefaultKTPLSalaryStructureJSON()
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := ParseSalaryStructureJSON(raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(parsed) != len(DefaultKTPLSalaryStructure()) {
		t.Fatalf("section count mismatch: got %d", len(parsed))
	}
}
