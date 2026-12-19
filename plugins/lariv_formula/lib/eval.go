package lib

import (
	"errors"
	"fmt"
	"math"
	"strings"

	"github.com/expr-lang/expr"
)

// ValidateFormula checks that formula is a valid expr expression against schema
// and evaluates to a numeric value.
func ValidateFormula(formula string, schema VariableSchema) error {
	f := strings.TrimSpace(formula)
	if f == "" {
		return errors.New("formula is required")
	}
	env := make(map[string]any, len(schema)+6)
	for name := range schema {
		env[name] = float64(1)
	}
	addBuiltinHelpers(env)
	_, err := expr.Compile(f, expr.Env(env), expr.AsFloat64())
	if err != nil {
		return fmt.Errorf("invalid formula %q: %w", f, err)
	}
	return nil
}

// EvalFormula converts schema variables into their AcceptedUnit, evaluates formula
// via expr using float64 arithmetic, and returns the result rounded to 6 decimal places.
// Extra values not listed in schema are passed through as raw float64s without conversion.
func EvalFormula(formula string, schema VariableSchema, values VariableValues) (Decimal, error) {
	f := strings.TrimSpace(formula)
	if f == "" {
		return Zero, errors.New("formula is empty")
	}
	env := make(map[string]any, len(schema)+len(values)+6)
	for name, def := range schema {
		m, ok := values[name]
		if !ok {
			return Zero, fmt.Errorf("missing value for variable %q", name)
		}
		converted, err := m.Convert(def.AcceptedUnit)
		if err != nil {
			return Zero, fmt.Errorf("variable %q: %w", name, err)
		}
		env[name] = converted.Float64()
	}
	for name, m := range values {
		if _, inSchema := schema[name]; inSchema {
			continue
		}
		env[name] = m.Value.Float64()
	}
	addBuiltinHelpers(env)

	prog, err := expr.Compile(f, expr.Env(env), expr.AsFloat64())
	if err != nil {
		return Zero, fmt.Errorf("compile formula %q: %w", f, err)
	}
	res, err := expr.Run(prog, env)
	if err != nil {
		return Zero, fmt.Errorf("run formula %q: %w", f, err)
	}
	v, ok := res.(float64)
	if !ok {
		return Zero, fmt.Errorf("formula %q did not return a number", f)
	}
	return DecimalFromFloat(v)
}

// addBuiltinHelpers exposes float64 math helpers (min, max, round, floor, ceil, abs)
// to compiled formula expressions.
func addBuiltinHelpers(env map[string]any) {
	env["min"] = func(a, b float64) float64 { return math.Min(a, b) }
	env["max"] = func(a, b float64) float64 { return math.Max(a, b) }
	env["round"] = func(a float64) float64 { return math.Round(a) }
	env["floor"] = func(a float64) float64 { return math.Floor(a) }
	env["ceil"] = func(a float64) float64 { return math.Ceil(a) }
	env["abs"] = func(a float64) float64 { return math.Abs(a) }
}
