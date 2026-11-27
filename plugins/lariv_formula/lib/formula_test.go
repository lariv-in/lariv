package lib

import "testing"

func TestDecimalParseAndArithmetic(t *testing.T) {
	a, err := ParseDecimal("12.345")
	if err != nil {
		t.Fatal(err)
	}
	b, err := ParseDecimal("0.005")
	if err != nil {
		t.Fatal(err)
	}
	if got := a.Add(b).String(); got != "12.35" {
		t.Fatalf("Add got %q, want 12.35", got)
	}
	if got := a.Sub(b).String(); got != "12.34" {
		t.Fatalf("Sub got %q, want 12.34", got)
	}
	p, _ := ParseDecimal("100.50")
	q, _ := ParseDecimal("3")
	if got := p.Mul(q).String(); got != "301.5" {
		t.Fatalf("Mul got %q, want 301.5", got)
	}
	d, err := p.Div(q)
	if err != nil {
		t.Fatal(err)
	}
	if got := d.String(); got != "33.5" {
		t.Fatalf("Div got %q, want 33.5", got)
	}
	if got := d.FormatCurrency("₹", 2); got != "₹ 33.50" {
		t.Fatalf("FormatCurrency got %q, want ₹ 33.50", got)
	}
}

func TestEvalFormulaWithUnits(t *testing.T) {
	schema := VariableSchema{
		"length": {Type: TypeLength, AcceptedUnit: "m"},
		"rate":   {Type: TypeDecimal, AcceptedUnit: "None"},
	}
	if err := ValidateFormula("length * rate", schema); err != nil {
		t.Fatalf("ValidateFormula failed: %v", err)
	}
	values := VariableValues{
		"length": {Kind: TypeLength, Value: mustDec("150"), Unit: "cm"},
		"rate":   {Kind: TypeDecimal, Value: mustDec("200"), Unit: "None"},
	}
	got, err := EvalFormula("length * rate", schema, values)
	if err != nil {
		t.Fatalf("EvalFormula failed: %v", err)
	}
	if got.String() != "300" {
		t.Fatalf("got %q, want 300", got.String())
	}
}
