package lib

import (
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"strings"

	"github.com/expr-lang/expr"
	hr "github.com/lariv-in/lariv/plugins/hr/lib"
)

var variableNameRE = regexp.MustCompile(`^[a-zA-Z_][a-zA-Z0-9_]*$`)

var reservedNames = map[string]bool{
	"min":           true,
	"max":           true,
	"round":         true,
	"floor":         true,
	"ceil":          true,
	"abs":           true,
	"basic_salary":  true,
	"gender":        true,
	"hourly_salary": true,
	"daily_salary":  true,
}

func addBuiltinHelpers(env map[string]any) {
	env["min"] = func(a, b float64) float64 { return math.Min(a, b) }
	env["max"] = func(a, b float64) float64 { return math.Max(a, b) }
	env["round"] = func(a float64) float64 { return math.Round(a) }
	env["floor"] = func(a float64) float64 { return math.Floor(a) }
	env["ceil"] = func(a float64) float64 { return math.Ceil(a) }
	env["abs"] = func(a float64) float64 { return math.Abs(a) }
}

func evalNumericExpr(expression string, env map[string]any) (float64, error) {
	f := strings.TrimSpace(expression)
	if f == "" {
		return 0, &hr.ValidationError{Msg: "expression is required"}
	}
	prog, err := expr.Compile(f, expr.Env(env), expr.AsFloat64())
	if err != nil {
		return 0, &hr.ValidationError{Msg: fmt.Sprintf("invalid expression %q: %v", f, err)}
	}
	res, err := expr.Run(prog, env)
	if err != nil {
		return 0, &hr.ValidationError{Msg: fmt.Sprintf("error evaluating %q: %v", f, err)}
	}
	v, ok := res.(float64)
	if !ok {
		return 0, &hr.ValidationError{Msg: fmt.Sprintf("expression %q did not evaluate to a number", f)}
	}
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, &hr.ValidationError{Msg: fmt.Sprintf("expression %q evaluated to a non-finite number", f)}
	}
	return v, nil
}

// ParseSalaryStructureJSON decodes a JSON array of SalarySection values,
// normalizing empty/whitespace inputs and nil slices to non-nil empty slices.
func ParseSalaryStructureJSON(raw string) ([]SalarySection, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return []SalarySection{}, nil
	}
	var sections []SalarySection
	if err := json.Unmarshal([]byte(trimmed), &sections); err != nil {
		return nil, &hr.ValidationError{Msg: fmt.Sprintf("salary_structure must be valid JSON: %v", err)}
	}
	if sections == nil {
		return []SalarySection{}, nil
	}
	for i := range sections {
		if sections[i].Rows == nil {
			sections[i].Rows = []SalaryRow{}
		}
	}
	return sections, nil
}

// MarshalSalaryStructureJSON encodes sections as a JSON array string.
func MarshalSalaryStructureJSON(sections []SalarySection) (string, error) {
	if sections == nil {
		sections = []SalarySection{}
	}
	for i := range sections {
		if sections[i].Rows == nil {
			sections[i].Rows = []SalaryRow{}
		}
	}
	b, err := json.Marshal(sections)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

// NormalizeSalarySections trims names, variable names, and expressions without mutating the input slice.
func NormalizeSalarySections(sections []SalarySection) []SalarySection {
	out := make([]SalarySection, len(sections))
	for i, sec := range sections {
		rows := make([]SalaryRow, len(sec.Rows))
		for j, r := range sec.Rows {
			rows[j] = SalaryRow{
				Name:         strings.TrimSpace(r.Name),
				VariableName: strings.TrimSpace(r.VariableName),
				Expression:   strings.TrimSpace(r.Expression),
				Currency:     r.Currency,
			}
		}
		out[i] = SalarySection{
			SectionName: strings.TrimSpace(sec.SectionName),
			Rows:        rows,
		}
	}
	return out
}

// ValidateAndEvaluate validates and evaluates input in strict order:
//   - Stage 0: basic_salary (>= 0, finite) and gender (lowercased/trimmed)
//   - Stage 1: salary_structure rows sequentially (each row sees only Stage 0 + preceding rows + helpers)
//   - Stage 2: hourly_salary (sees Stage 0 + whole table + helpers, never daily_salary or itself)
//   - Stage 3: daily_salary (sees Stage 0 + whole table + hourly_salary if set + helpers, never itself)
func ValidateAndEvaluate(input SalaryInput) (EvaluatedSalary, error) {
	if math.IsNaN(input.BasicSalary) || math.IsInf(input.BasicSalary, 0) || input.BasicSalary < 0 {
		return EvaluatedSalary{}, &hr.ValidationError{Msg: "basic_salary must be a finite non-negative number"}
	}
	gender := strings.ToLower(strings.TrimSpace(input.Gender))
	env := map[string]any{
		"basic_salary": input.BasicSalary,
		"gender":       gender,
	}
	addBuiltinHelpers(env)
	seen := map[string]bool{
		"basic_salary": true,
		"gender":       true,
	}

	out := EvaluatedSalary{
		BasicSalary: input.BasicSalary,
		Sections:    make([]EvaluatedSection, 0, len(input.SalaryStructure)),
	}

	for si, sec := range input.SalaryStructure {
		secName := strings.TrimSpace(sec.SectionName)
		if secName == "" {
			return EvaluatedSalary{}, &hr.ValidationError{Msg: fmt.Sprintf("section %d: section_name is required", si+1)}
		}
		evalRows := make([]EvaluatedRow, 0, len(sec.Rows))
		for ri, row := range sec.Rows {
			name := strings.TrimSpace(row.Name)
			varName := strings.TrimSpace(row.VariableName)
			expression := strings.TrimSpace(row.Expression)
			if name == "" {
				return EvaluatedSalary{}, &hr.ValidationError{Msg: fmt.Sprintf("section %q row %d: name is required", secName, ri+1)}
			}
			if varName == "" {
				return EvaluatedSalary{}, &hr.ValidationError{Msg: fmt.Sprintf("section %q row %q: variable_name is required", secName, name)}
			}
			if !variableNameRE.MatchString(varName) {
				return EvaluatedSalary{}, &hr.ValidationError{Msg: fmt.Sprintf("section %q row %q: invalid variable_name %q (must match %s)", secName, name, varName, variableNameRE.String())}
			}
			if reservedNames[varName] {
				return EvaluatedSalary{}, &hr.ValidationError{Msg: fmt.Sprintf("section %q row %q: variable_name %q is reserved", secName, name, varName)}
			}
			if seen[varName] {
				return EvaluatedSalary{}, &hr.ValidationError{Msg: fmt.Sprintf("section %q row %q: duplicate variable_name %q", secName, name, varName)}
			}
			val, err := evalNumericExpr(expression, env)
			if err != nil {
				return EvaluatedSalary{}, &hr.ValidationError{Msg: fmt.Sprintf("section %q row %q (%s): %s", secName, name, varName, err.Error())}
			}
			env[varName] = val
			seen[varName] = true
			evalRows = append(evalRows, EvaluatedRow{
				SalaryRow: SalaryRow{
					Name:         name,
					VariableName: varName,
					Expression:   expression,
					Currency:     row.Currency,
				},
				Value: val,
			})
		}
		out.Sections = append(out.Sections, EvaluatedSection{
			SectionName: secName,
			Rows:        evalRows,
		})
	}

	if hourlyExpr := strings.TrimSpace(input.HourlySalary); hourlyExpr != "" {
		val, err := evalNumericExpr(hourlyExpr, env)
		if err != nil {
			return EvaluatedSalary{}, &hr.ValidationError{Msg: fmt.Sprintf("hourly_salary: %s", err.Error())}
		}
		out.HourlySalary = val
		out.HourlySalarySet = true
		env["hourly_salary"] = val
	}

	if dailyExpr := strings.TrimSpace(input.DailySalary); dailyExpr != "" {
		val, err := evalNumericExpr(dailyExpr, env)
		if err != nil {
			return EvaluatedSalary{}, &hr.ValidationError{Msg: fmt.Sprintf("daily_salary: %s", err.Error())}
		}
		out.DailySalary = val
		out.DailySalarySet = true
	}

	return out, nil
}

// EvaluateBestEffort evaluates input for read-only display, capturing per-row
// and hourly/daily errors inline rather than failing the whole structure.
func EvaluateBestEffort(input SalaryInput) EvaluatedSalary {
	basic := input.BasicSalary
	if math.IsNaN(basic) || math.IsInf(basic, 0) || basic < 0 {
		basic = 0
	}
	gender := strings.ToLower(strings.TrimSpace(input.Gender))
	env := map[string]any{
		"basic_salary": basic,
		"gender":       gender,
	}
	addBuiltinHelpers(env)
	seen := map[string]bool{
		"basic_salary": true,
		"gender":       true,
	}

	out := EvaluatedSalary{
		BasicSalary: basic,
		Sections:    make([]EvaluatedSection, 0, len(input.SalaryStructure)),
	}

	for _, sec := range input.SalaryStructure {
		evalRows := make([]EvaluatedRow, 0, len(sec.Rows))
		for _, row := range sec.Rows {
			clean := SalaryRow{
				Name:         strings.TrimSpace(row.Name),
				VariableName: strings.TrimSpace(row.VariableName),
				Expression:   strings.TrimSpace(row.Expression),
				Currency:     row.Currency,
			}
			er := EvaluatedRow{SalaryRow: clean}
			switch {
			case clean.VariableName == "":
				er.Error = "variable_name is required"
			case !variableNameRE.MatchString(clean.VariableName):
				er.Error = fmt.Sprintf("invalid variable_name %q", clean.VariableName)
			case reservedNames[clean.VariableName]:
				er.Error = fmt.Sprintf("variable_name %q is reserved", clean.VariableName)
			case seen[clean.VariableName]:
				er.Error = fmt.Sprintf("duplicate variable_name %q", clean.VariableName)
			default:
				val, err := evalNumericExpr(clean.Expression, env)
				if err != nil {
					er.Error = err.Error()
				} else {
					er.Value = val
					env[clean.VariableName] = val
					seen[clean.VariableName] = true
				}
			}
			evalRows = append(evalRows, er)
		}
		out.Sections = append(out.Sections, EvaluatedSection{
			SectionName: strings.TrimSpace(sec.SectionName),
			Rows:        evalRows,
		})
	}

	if hourlyExpr := strings.TrimSpace(input.HourlySalary); hourlyExpr != "" {
		out.HourlySalarySet = true
		val, err := evalNumericExpr(hourlyExpr, env)
		if err != nil {
			out.HourlySalaryError = err.Error()
		} else {
			out.HourlySalary = val
			env["hourly_salary"] = val
		}
	}

	if dailyExpr := strings.TrimSpace(input.DailySalary); dailyExpr != "" {
		out.DailySalarySet = true
		val, err := evalNumericExpr(dailyExpr, env)
		if err != nil {
			out.DailySalaryError = err.Error()
		} else {
			out.DailySalary = val
		}
	}

	return out
}
