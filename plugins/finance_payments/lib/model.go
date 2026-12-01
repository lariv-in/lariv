package lib

import (
	"time"

	"github.com/lariv-in/lariv/core"
	pgdb "github.com/lariv-in/lariv/plugins/pgdb/lib"
)

// installModels registers the payments model the list search evaluates Lucene queries against.
func installModels(app *core.App) {
	app.SetItem(paymentModel(), "models", busNamespace, "payment")
}

// paymentModel is the search model of finance_payments.payments, with every column of the table.
func paymentModel() *pgdb.Model {
	return &pgdb.Model{
		Schema:             "finance_payments",
		Table:              "payments",
		DefaultSearchField: "number",
		Fields: []pgdb.ModelField{
			&pgdb.Field[int64]{Column: "id", Required: true, HasDef: true},
			&pgdb.Field[*time.Time]{Column: "created_at"},
			&pgdb.Field[*time.Time]{Column: "updated_at"},
			&pgdb.Field[int64]{Column: "transacting_party_id", Required: true},
			&pgdb.Field[float64]{Column: "amount", Required: true},
			&pgdb.Field[time.Time]{Column: "datetime", Required: true},
			&pgdb.Field[string]{Column: "number", Required: true},
			&pgdb.Field[int64]{Column: "journal_entry_id", Required: true},
		},
	}
}
