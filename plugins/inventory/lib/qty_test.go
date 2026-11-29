package lib

import (
	"strings"
	"testing"

	formula "github.com/lariv-in/lariv/plugins/lariv_formula/lib"
)

func mustDec(t *testing.T, raw string) formula.Decimal {
	t.Helper()
	d, err := formula.ParseDecimal(raw)
	if err != nil {
		t.Fatalf("parse %q: %v", raw, err)
	}
	return d
}

func qtyLine(sign QtySign, qty, unit, ty string) QtyLine {
	d, err := formula.ParseDecimal(qty)
	if err != nil {
		panic(err)
	}
	return QtyLine{Sign: sign, Qty: d, QtyUnit: unit, QtyType: ty}
}

func TestSumOnHand(t *testing.T) {
	got, err := sumOnHand("length", "cm", []QtyLine{
		qtyLine(QtyAdd, "1", "m", "length"),
		qtyLine(QtySubtract, "50", "cm", "length"),
	})
	if err != nil || got.String() != "50" {
		t.Fatalf("length cm = %s err=%v", got, err)
	}
	got, err = sumOnHand("length", "mm", []QtyLine{qtyLine(QtyAdd, "1", "cm", "length")})
	if err != nil || got.String() != "10" {
		t.Fatalf("1cm in mm = %s err=%v", got, err)
	}
	got, err = sumOnHand("decimal", "", []QtyLine{
		qtyLine(QtyAdd, "10", "", "decimal"),
		qtyLine(QtySubtract, "4", "", "decimal"),
	})
	if err != nil || got.String() != "6" {
		t.Fatalf("signed decimal = %s err=%v", got, err)
	}
	got, err = sumOnHand("weight", "kg", []QtyLine{
		qtyLine(QtyAdd, "1.5", "kg", "weight"),
		qtyLine(QtySubtract, "0.25", "kilogram", "weight"),
	})
	if err != nil || got.String() != "1.25" {
		t.Fatalf("weight kg = %s err=%v", got, err)
	}
	got, err = sumOnHand("weight", "g", []QtyLine{
		qtyLine(QtyAdd, "1", "kg", "weight"),
		qtyLine(QtySubtract, "250", "g", "weight"),
		qtyLine(QtyAdd, "1", "lb", "weight"),
	})
	if err != nil || got.String() != "1203.592" {
		t.Fatalf("weight g = %s err=%v", got, err)
	}
}

func TestCheckLine(t *testing.T) {
	_, _, err := checkLine("quantity", "", mustDec(t, "1.5"), "", "quantity")
	if err == nil || !strings.Contains(err.Error(), "whole number") {
		t.Fatalf("quantity fraction err = %v", err)
	}
	_, _, err = checkLine("decimal", "", mustDec(t, "1"), "mm", "length")
	if err == nil || !strings.Contains(err.Error(), "type") {
		t.Fatalf("type mismatch err = %v", err)
	}
	_, _, err = checkLine("decimal", "box", mustDec(t, "1"), "crate", "decimal")
	if err == nil || !strings.Contains(err.Error(), "unit") {
		t.Fatalf("unit mismatch err = %v", err)
	}
	ty, unit, err := checkLine("decimal", "box", mustDec(t, "2"), "box", "decimal")
	if err != nil || ty != "decimal" || unit != "box" {
		t.Fatalf("matching unit = %s %s %v", ty, unit, err)
	}
}

func TestStockDisplayUnit(t *testing.T) {
	if got, err := stockDisplayUnit(formula.TypeQuantity, "box"); err != nil || got != "" {
		t.Fatalf("quantity unit = %q %v", got, err)
	}
	if got, err := stockDisplayUnit(formula.TypeLength, "cm"); err != nil || got != "cm" {
		t.Fatalf("length unit = %q %v", got, err)
	}
	if got, err := stockDisplayUnit(formula.TypeWeight, "kilogram"); err != nil || got != "kg" {
		t.Fatalf("kilogram = %q %v", got, err)
	}
	if got, err := stockDisplayUnit(formula.TypeWeight, "grams"); err != nil || got != "g" {
		t.Fatalf("grams = %q %v", got, err)
	}
	if got, err := stockDisplayUnit(formula.TypeWeight, "pound"); err != nil || got != "lb" {
		t.Fatalf("pound = %q %v", got, err)
	}
}

func TestOutExceeds(t *testing.T) {
	over, err := outExceeds("decimal", "", []QtyLine{qtyLine(QtyAdd, "10", "", "decimal")}, []QtyLine{qtyLine(QtyAdd, "11", "", "decimal")})
	if err != nil || !over {
		t.Fatalf("overdraw = %v %v", over, err)
	}
	over, err = outExceeds("decimal", "", []QtyLine{qtyLine(QtyAdd, "10", "", "decimal")}, []QtyLine{qtyLine(QtyAdd, "4", "", "decimal")})
	if err != nil || over {
		t.Fatalf("within = %v %v", over, err)
	}
}
