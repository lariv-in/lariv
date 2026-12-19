package lib

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	formula "github.com/lariv-in/lariv/plugins/lariv_formula/lib"
)

// TemplateLineSpec defines one journal entry item template line.
type TemplateLineSpec struct {
	AccountID int64  `json:"account_id"`
	Formula   string `json:"formula"`
}

// EvaluatedTemplateLine is a concrete GL posting line produced from a TemplateLineSpec.
type EvaluatedTemplateLine struct {
	AccountID int64
	Amount    formula.Decimal
}

// ParseTemplateLines parses JSON template lines, returning nil when raw is blank or "[]".
// Every present line must have a positive account_id and a non-empty formula.
func ParseTemplateLines(raw string) ([]TemplateLineSpec, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || trimmed == "[]" {
		return nil, nil
	}
	var lines []TemplateLineSpec
	if err := json.Unmarshal([]byte(trimmed), &lines); err != nil {
		return nil, fmt.Errorf("invalid journal template lines JSON: %w", err)
	}
	for i := range lines {
		lines[i].Formula = strings.TrimSpace(lines[i].Formula)
		if lines[i].AccountID <= 0 {
			return nil, fmt.Errorf("line %d: account is required", i+1)
		}
		if lines[i].Formula == "" {
			return nil, fmt.Errorf("line %d: formula is required", i+1)
		}
	}
	return lines, nil
}

// ValidateTemplateLines validates formula syntax for every line against schema.
func ValidateTemplateLines(lines []TemplateLineSpec, schema formula.VariableSchema) error {
	for i, l := range lines {
		if l.AccountID <= 0 {
			return fmt.Errorf("line %d: account is required", i+1)
		}
		if err := formula.ValidateFormula(l.Formula, schema); err != nil {
			return fmt.Errorf("line %d: %w", i+1, err)
		}
	}
	return nil
}

// EvaluateTemplateLines evaluates all template lines and skips zero-amount lines.
// If requireBalanced is true, returns an error when the sum of non-zero lines != 0.
func EvaluateTemplateLines(
	lines []TemplateLineSpec,
	schema formula.VariableSchema,
	values formula.VariableValues,
	requireBalanced bool,
) ([]EvaluatedTemplateLine, error) {
	out := make([]EvaluatedTemplateLine, 0, len(lines))
	total := formula.Zero
	for i, l := range lines {
		amt, err := formula.EvalFormula(l.Formula, schema, values)
		if err != nil {
			return nil, fmt.Errorf("line %d: %w", i+1, err)
		}
		if amt.IsZero() {
			continue
		}
		total = total.Add(amt)
		out = append(out, EvaluatedTemplateLine{
			AccountID: l.AccountID,
			Amount:    amt,
		})
	}
	if requireBalanced && !total.IsZero() {
		return nil, fmt.Errorf("journal template lines do not balance (net %s)", total.String())
	}
	return out, nil
}

// ValidateLinesBalanced checks that evaluated lines are non-empty and sum to zero.
func ValidateLinesBalanced(lines []EvaluatedTemplateLine) error {
	if len(lines) == 0 {
		return errors.New("at least one non-zero journal line is required")
	}
	total := formula.Zero
	for _, l := range lines {
		total = total.Add(l.Amount)
	}
	if !total.IsZero() {
		return fmt.Errorf("journal lines must balance to 0 (got %s)", total.String())
	}
	return nil
}
