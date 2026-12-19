package lib

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

// VariableType identifies the physical/numeric domain of a formula variable.
type VariableType string

// Supported VariableType domains.
const (
	TypeLength   VariableType = "length"
	TypeWeight   VariableType = "weight"
	TypeDuration VariableType = "duration"
	TypeQuantity VariableType = "quantity"
	TypeDecimal  VariableType = "decimal"
	TypePercent  VariableType = "percent"
)

// AllVariableTypes returns the supported variable types in display order.
func AllVariableTypes() []VariableType {
	return []VariableType{
		TypeLength,
		TypeWeight,
		TypeDuration,
		TypeQuantity,
		TypeDecimal,
		TypePercent,
	}
}

// ParseVariableType parses a variable type name case-insensitively.
func ParseVariableType(raw string) (VariableType, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "length":
		return TypeLength, nil
	case "weight":
		return TypeWeight, nil
	case "duration":
		return TypeDuration, nil
	case "quantity":
		return TypeQuantity, nil
	case "decimal":
		return TypeDecimal, nil
	case "percent":
		return TypePercent, nil
	default:
		return "", fmt.Errorf("unknown variable type %q", raw)
	}
}

// unitScales maps VariableType -> unit name -> multiplier to the canonical unit of that type.
var unitScales = map[VariableType]map[string]Decimal{
	TypeLength: {
		"mm": mustDec("0.001"),
		"cm": mustDec("0.01"),
		"m":  mustDec("1"),
		"km": mustDec("1000"),
		"in": mustDec("0.0254"),
		"ft": mustDec("0.3048"),
		"yd": mustDec("0.9144"),
	},
	TypeWeight: {
		"mg": mustDec("0.000001"),
		"g":  mustDec("0.001"),
		"kg": mustDec("1"),
		"t":  mustDec("1000"),
		"oz": mustDec("0.028350"),
		"lb": mustDec("0.453592"),
	},
	TypeDuration: {
		"s":   mustDec("1"),
		"min": mustDec("60"),
		"h":   mustDec("3600"),
		"d":   mustDec("86400"),
	},
	TypeQuantity: {
		"Number": mustDec("1"),
		"Dozen":  mustDec("12"),
		"Pair":   mustDec("2"),
		"Gross":  mustDec("144"),
	},
	TypeDecimal: {
		"None": mustDec("1"),
		"":     mustDec("1"),
	},
	TypePercent: {
		"%":    mustDec("1"),
		"None": mustDec("1"),
		"":     mustDec("1"),
	},
}

// mustDec parses a trusted literal unit factor at init time and panics on error.
func mustDec(s string) Decimal {
	d, err := ParseDecimal(s)
	if err != nil {
		panic(err)
	}
	return d
}

// DefaultUnit returns the default unit for a VariableType.
func DefaultUnit(t VariableType) string {
	switch t {
	case TypeLength:
		return "m"
	case TypeWeight:
		return "kg"
	case TypeDuration:
		return "h"
	case TypeQuantity:
		return "Number"
	case TypePercent:
		return "%"
	default:
		return "None"
	}
}

// UnitsForType returns the valid units for t.
func UnitsForType(t VariableType) []string {
	switch t {
	case TypeLength:
		return []string{"mm", "cm", "m", "km", "in", "ft", "yd"}
	case TypeWeight:
		return []string{"mg", "g", "kg", "t", "oz", "lb"}
	case TypeDuration:
		return []string{"s", "min", "h", "d"}
	case TypeQuantity:
		return []string{"Number", "Pair", "Dozen", "Gross"}
	case TypePercent:
		return []string{"%"}
	default:
		return []string{"None"}
	}
}

// VariableDef defines one variable in a product or template schema.
type VariableDef struct {
	Type VariableType `json:"type"`
	// AcceptedUnit is the unit that supplied Measures are converted into before evaluation.
	AcceptedUnit string `json:"accepted_unit"`
}

// VariableSchema maps variable names to their definitions.
type VariableSchema map[string]VariableDef

// Measure is a concrete value with a VariableType and Unit.
type Measure struct {
	Kind  VariableType `json:"kind"`
	Value Decimal      `json:"value"`
	Unit  string       `json:"unit"`
}

// VariableValues maps variable names to concrete Measures.
type VariableValues map[string]Measure

// Convert converts m to targetUnit within the same VariableType.
func (m Measure) Convert(targetUnit string) (Decimal, error) {
	if m.Unit == targetUnit || targetUnit == "" {
		return m.Value, nil
	}
	scales, ok := unitScales[m.Kind]
	if !ok {
		return Zero, fmt.Errorf("unsupported measure kind %q", m.Kind)
	}
	srcScale, ok := scales[m.Unit]
	if !ok {
		return Zero, fmt.Errorf("unit %q is not valid for %s", m.Unit, m.Kind)
	}
	dstScale, ok := scales[targetUnit]
	if !ok {
		return Zero, fmt.Errorf("unit %q is not valid for %s", targetUnit, m.Kind)
	}
	canonical := m.Value.Mul(srcScale)
	return canonical.Div(dstScale)
}

// ParseSchema parses a JSON object into a VariableSchema.
func ParseSchema(raw string) (VariableSchema, error) {
	s := strings.TrimSpace(raw)
	if s == "" || s == "{}" {
		return VariableSchema{}, nil
	}
	var out VariableSchema
	if err := json.Unmarshal([]byte(s), &out); err != nil {
		return nil, fmt.Errorf("invalid variable schema JSON: %w", err)
	}
	for name, def := range out {
		t, err := ParseVariableType(string(def.Type))
		if err != nil {
			return nil, fmt.Errorf("variable %q: %w", name, err)
		}
		def.Type = t
		if def.AcceptedUnit == "" {
			def.AcceptedUnit = DefaultUnit(t)
		}
		if _, ok := unitScales[t][def.AcceptedUnit]; !ok {
			return nil, fmt.Errorf("variable %q: invalid unit %q for %s", name, def.AcceptedUnit, t)
		}
		out[name] = def
	}
	return out, nil
}

// SchemaToJSON serializes schema deterministically.
func SchemaToJSON(schema VariableSchema) (string, error) {
	if len(schema) == 0 {
		return "{}", nil
	}
	b, err := json.Marshal(schema)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

// ParseValues parses a JSON object into VariableValues.
func ParseValues(raw string) (VariableValues, error) {
	s := strings.TrimSpace(raw)
	if s == "" || s == "{}" {
		return VariableValues{}, nil
	}
	var out VariableValues
	if err := json.Unmarshal([]byte(s), &out); err != nil {
		return nil, fmt.Errorf("invalid variable values JSON: %w", err)
	}
	for name, m := range out {
		t, err := ParseVariableType(string(m.Kind))
		if err != nil {
			return nil, fmt.Errorf("variable %q: %w", name, err)
		}
		m.Kind = t
		if m.Unit == "" {
			m.Unit = DefaultUnit(t)
		}
		if _, ok := unitScales[t][m.Unit]; !ok {
			return nil, fmt.Errorf("variable %q: invalid unit %q for %s", name, m.Unit, t)
		}
		out[name] = m
	}
	return out, nil
}

// ValuesToJSON serializes values deterministically.
func ValuesToJSON(values VariableValues) (string, error) {
	if len(values) == 0 {
		return "{}", nil
	}
	b, err := json.Marshal(values)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

// FormatValuesDisplay formats variable values into a human-readable summary string.
func FormatValuesDisplay(values VariableValues) string {
	if len(values) == 0 {
		return ""
	}
	keys := make([]string, 0, len(values))
	for k := range values {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		m := values[k]
		unit := m.Unit
		if unit == "None" {
			unit = ""
		}
		if unit != "" {
			parts = append(parts, fmt.Sprintf("%s: %s %s", k, m.Value.String(), unit))
		} else {
			parts = append(parts, fmt.Sprintf("%s: %s", k, m.Value.String()))
		}
	}
	return strings.Join(parts, ", ")
}
