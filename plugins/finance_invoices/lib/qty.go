package lib

import (
	"fmt"
	"slices"
	"strings"

	formula "github.com/lariv-in/lariv/plugins/lariv_formula/lib"
)

// normalizeQtyMeasure resolves a line's quantity measure kind and unit.
//
// An empty kind is a count (quantity / Number). An empty unit becomes the
// kind's default unit. The magnitude is not converted: it is what multiplies
// the price of one product.
func normalizeQtyMeasure(kind, unit string) (string, string, error) {
	kind = strings.TrimSpace(kind)
	ty := formula.TypeQuantity
	if kind != "" {
		parsed, err := formula.ParseVariableType(kind)
		if err != nil {
			return "", "", fmt.Errorf("unknown quantity kind %q", kind)
		}
		ty = parsed
	}
	unit = strings.TrimSpace(unit)
	if unit == "" {
		unit = formula.DefaultUnit(ty)
	}
	if !slices.Contains(formula.UnitsForType(ty), unit) {
		return "", "", fmt.Errorf("unit %q is not valid for %s", unit, ty)
	}
	return string(ty), unit, nil
}

// qtyLabel formats a stored quantity measure for display (`5 Number`, `2 cm`).
func qtyLabel(qty, unit string) string {
	switch unit {
	case "", "None":
		return qty
	default:
		return qty + " " + unit
	}
}
