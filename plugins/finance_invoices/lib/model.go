package lib

import (
	"time"

	"github.com/lariv-in/lariv/core"
	pgdb "github.com/lariv-in/lariv/plugins/pgdb/lib"
)

func installModels(app *core.App) {
	for _, spec := range []struct {
		key   string
		table string
	}{
		{"quotation", "quotation_invoices"},
		{"draft", "draft_invoices"},
		{"posted", "posted_invoices"},
		{"cancelled", "cancelled_invoices"},
	} {
		app.SetItem(&pgdb.Model{
			Schema:             "finance_invoices",
			Table:              spec.table,
			DefaultSearchField: "number",
			Fields: []pgdb.ModelField{
				&pgdb.Field[int64]{Column: "id", Required: true, HasDef: true},
				&pgdb.Field[*string]{Column: "number"},
				&pgdb.Field[*string]{Column: "reference"},
				&pgdb.Field[time.Time]{Column: "datetime", Required: true},
				&pgdb.Field[int64]{Column: "transacting_party_id", Required: true},
			},
		}, "models", busNamespace, spec.key)
	}
}
