package lib

import (
	"fmt"
	"strings"

	formula "github.com/lariv-in/lariv/plugins/lariv_formula/lib"
)

// QtySign specifies whether a movement line adds to or subtracts from on-hand quantity.
type QtySign int

const (
	// QtyAdd adds the line's converted quantity to the running total (in movements
	// and process movement output lines).
	QtyAdd QtySign = iota
	// QtySubtract subtracts the line's converted quantity from the running total
	// (out movements and process movement input lines).
	QtySubtract
)

// QtyLine is one movement line contributing to a stock's on-hand quantity.
type QtyLine struct {
	// Sign controls whether Qty is added to or subtracted from the stock balance.
	Sign QtySign
	// Qty is the line quantity in QtyUnit.
	Qty formula.Decimal
	// QtyUnit is the unit of Qty (length/weight units are converted to the stock's display unit).
	QtyUnit string
	// QtyType is the formula variable type name and must match the stock's type.
	QtyType string
}

func typeLabel(raw string) string {
	ty, err := formula.ParseVariableType(raw)
	if err != nil {
		return raw
	}
	switch ty {
	case formula.TypeLength:
		return "Length"
	case formula.TypeWeight:
		return "Weight"
	case formula.TypeDuration:
		return "Duration"
	case formula.TypeQuantity:
		return "Quantity"
	case formula.TypeDecimal:
		return "Decimal"
	case formula.TypePercent:
		return "Percent"
	default:
		return raw
	}
}

func formatOnHand(qty formula.Decimal, unit string) string {
	unit = strings.TrimSpace(unit)
	if unit == "" {
		return qty.String()
	}
	return qty.String() + " " + unit
}

func parseQty(raw string) (formula.Decimal, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return formula.Zero, fmt.Errorf("quantity is required")
	}
	qty, err := formula.ParseDecimal(s)
	if err != nil {
		return formula.Zero, fmt.Errorf("invalid quantity `%s`", s)
	}
	if qty.Cmp(formula.Zero) < 0 {
		return formula.Zero, fmt.Errorf("quantity cannot be negative")
	}
	return qty, nil
}

func typeUsesUnit(ty formula.VariableType) bool {
	return ty == formula.TypeLength || ty == formula.TypeWeight
}

func stockDisplayUnit(ty formula.VariableType, unit string) (string, error) {
	if typeUsesUnit(ty) {
		return normalizeUnit(ty, unit)
	}
	return "", nil
}

var unitAliases = map[string]string{
	"millimeter": "mm", "millimetre": "mm",
	"centimeter": "cm", "centimetre": "cm",
	"meter": "m", "metre": "m",
	"kilometer": "km", "kilometre": "km",
	"inch": "in", "foot": "ft", "feet": "ft", "yard": "yd",
	"milligram": "mg", "gram": "g", "grams": "g",
	"kilogram": "kg", "kilograms": "kg",
	"tonne": "t", "ton": "t",
	"pound": "lb", "pounds": "lb", "ounce": "oz", "ounces": "oz",
}

func canonicalUnit(unit string) string {
	u := strings.ToLower(strings.TrimSpace(unit))
	if alias, ok := unitAliases[u]; ok {
		return alias
	}
	return strings.TrimSpace(unit)
}

func normalizeUnit(ty formula.VariableType, unit string) (string, error) {
	switch ty {
	case formula.TypeLength:
		if strings.TrimSpace(unit) == "" {
			return "", fmt.Errorf("length unit is required")
		}
		u := canonicalUnit(unit)
		if !knownUnit(ty, u) {
			return "", fmt.Errorf("unknown length unit `%s`", unit)
		}
		return u, nil
	case formula.TypeWeight:
		if strings.TrimSpace(unit) == "" {
			return "kg", nil
		}
		u := canonicalUnit(unit)
		if !knownUnit(ty, u) {
			return "", fmt.Errorf("unknown weight unit `%s`", unit)
		}
		return u, nil
	default:
		return strings.TrimSpace(unit), nil
	}
}

func knownUnit(ty formula.VariableType, unit string) bool {
	for _, u := range formula.UnitsForType(ty) {
		if u == unit {
			return true
		}
	}
	return false
}

// checkLine checks a line against its stock and returns the stored type and unit.
func checkLine(stockType, stockUnit string, qty formula.Decimal, lineUnit, lineType string) (string, string, error) {
	stockTy, err := formula.ParseVariableType(stockType)
	if err != nil {
		return "", "", fmt.Errorf("unknown quantity type `%s`", stockType)
	}
	lineTy, err := formula.ParseVariableType(lineType)
	if err != nil {
		return "", "", fmt.Errorf("unknown quantity type `%s`", lineType)
	}
	if stockTy != lineTy {
		return "", "", fmt.Errorf("line type must match the stock")
	}
	unit, err := normalizeUnit(lineTy, lineUnit)
	if err != nil {
		return "", "", err
	}
	stockUnitNorm, err := normalizeUnit(stockTy, stockUnit)
	if err != nil {
		return "", "", err
	}
	if !typeUsesUnit(lineTy) && unit != stockUnitNorm {
		return "", "", fmt.Errorf("line unit must match the stock")
	}
	if lineTy == formula.TypeQuantity && strings.Contains(qty.String(), ".") {
		return "", "", fmt.Errorf("quantity must be a whole number")
	}
	if typeUsesUnit(lineTy) {
		if _, err := convertQty(qty, lineTy, unit, stockUnitNorm); err != nil {
			return "", "", err
		}
	}
	return string(lineTy), unit, nil
}

// sumOnHand returns the signed sum of lines in the stock's display unit.
func sumOnHand(stockType, stockUnit string, lines []QtyLine) (formula.Decimal, error) {
	stockTy, err := formula.ParseVariableType(stockType)
	if err != nil {
		return formula.Zero, fmt.Errorf("unknown quantity type `%s`", stockType)
	}
	stockUnitNorm, err := normalizeUnit(stockTy, stockUnit)
	if err != nil {
		return formula.Zero, err
	}
	total := formula.Zero
	for _, line := range lines {
		lineTy, err := formula.ParseVariableType(line.QtyType)
		if err != nil {
			return formula.Zero, fmt.Errorf("unknown quantity type `%s`", line.QtyType)
		}
		if lineTy != stockTy {
			return formula.Zero, fmt.Errorf("line type must match the stock")
		}
		unit, err := normalizeUnit(lineTy, line.QtyUnit)
		if err != nil {
			return formula.Zero, err
		}
		var qty formula.Decimal
		if typeUsesUnit(lineTy) {
			qty, err = convertQty(line.Qty, lineTy, unit, stockUnitNorm)
			if err != nil {
				return formula.Zero, err
			}
		} else {
			if unit != stockUnitNorm {
				return formula.Zero, fmt.Errorf("line unit must match the stock")
			}
			if lineTy == formula.TypeQuantity && strings.Contains(line.Qty.String(), ".") {
				return formula.Zero, fmt.Errorf("quantity must be a whole number")
			}
			qty = line.Qty
		}
		if line.Sign == QtySubtract {
			qty = qty.Neg()
		}
		total = total.Add(qty)
	}
	return total, nil
}

func convertQty(qty formula.Decimal, ty formula.VariableType, from, to string) (formula.Decimal, error) {
	if from == to {
		return qty, nil
	}
	return (formula.Measure{Kind: ty, Value: qty, Unit: from}).Convert(to)
}

// outExceeds reports whether taken quantity is more than the selected sources hold.
func outExceeds(stockType, stockUnit string, available, taken []QtyLine) (bool, error) {
	have, err := sumOnHand(stockType, stockUnit, available)
	if err != nil {
		return false, err
	}
	want, err := sumOnHand(stockType, stockUnit, taken)
	if err != nil {
		return false, err
	}
	return want.Cmp(have) > 0, nil
}
