package lib

import (
	"fmt"
	"strings"
	"time"

	"github.com/lariv-in/lariv/core"
	formula "github.com/lariv-in/lariv/plugins/lariv_formula/lib"
	pgdb "github.com/lariv-in/lariv/plugins/pgdb/lib"
)

type TaxKind string

const (
	TaxKindLevied      TaxKind = "levied"
	TaxKindWithholding TaxKind = "withholding"
)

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

type Tax struct {
	ID         int64
	CreatedAt  *time.Time
	UpdatedAt  *time.Time
	Name       string
	Percentage formula.Decimal
	TaxType    TaxKind
}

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
