package lib

import (
	"fmt"
	"strings"
	"time"

	"github.com/lariv-in/lariv/core"
	formula "github.com/lariv-in/lariv/plugins/lariv_formula/lib"
	pgdb "github.com/lariv-in/lariv/plugins/pgdb/lib"
)

// TaxKind classifies how a tax affects invoice totals and journal balancing.
type TaxKind string

const (
	// TaxKindLevied represents a tax added to the invoice base whose journal template must balance to zero.
	TaxKindLevied TaxKind = "levied"
	// TaxKindWithholding represents a tax withheld from settlement whose journal template is not required to balance standalone.
	TaxKindWithholding TaxKind = "withholding"
)

// ParseTaxKind parses raw (case-insensitive, trimmed) into a TaxKind.
func ParseTaxKind(raw string) (TaxKind, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "levied":
		return TaxKindLevied, nil
	case "withholding":
		return TaxKindWithholding, nil
	default:
		return "", fmt.Errorf("invalid tax type %q", raw)
	}
}

// Tax represents a row in finance_taxes.taxes.
type Tax struct {
	ID         int64
	CreatedAt  *time.Time
	UpdatedAt  *time.Time
	Name       string
	Percentage formula.Decimal
	TaxType    TaxKind
}

// Label formats the tax for pickers and display chips as "<Name> (<Percentage>%)".
func (t Tax) Label() string {
	return fmt.Sprintf("%s (%s%%)", t.Name, t.Percentage.String())
}

func installModels(app *core.App) {
	app.SetItem(&pgdb.Model{
		Schema:             "finance_taxes",
		Table:              "taxes",
		DefaultSearchField: "name",
		Fields: []pgdb.ModelField{
			&pgdb.Field[int64]{Column: "id", Required: true, HasDef: true},
			&pgdb.Field[*time.Time]{Column: "created_at"},
			&pgdb.Field[*time.Time]{Column: "updated_at"},
			&pgdb.Field[string]{Column: "name", Required: true},
			&pgdb.Field[string]{Column: "percentage", Required: true, Expression: "percentage::text"},
			&pgdb.Field[string]{Column: "tax_type", Required: true, Expression: "tax_type::text"},
		},
	}, "models", busNamespace, "tax")
}
