package lib

import (
	"time"

	"github.com/lariv-in/lariv/core"
	pgdb "github.com/lariv-in/lariv/plugins/pgdb/lib"
)

func installModels(app *core.App) {
	app.SetItem(&pgdb.Model{
		Schema:             "finance_purchases",
		Table:              "draft_purchases",
		DefaultSearchField: "number",
		Fields: []pgdb.ModelField{
			&pgdb.Field[int64]{Column: "id", Required: true, HasDef: true},
			&pgdb.Field[*string]{Column: "number"},
			&pgdb.Field[*string]{Column: "reference"},
			&pgdb.Field[time.Time]{Column: "datetime", Required: true},
			&pgdb.Field[int64]{Column: "transacting_party_id", Required: true},
		},
	}, "models", busNamespace, "draft_purchase")

	app.SetItem(&pgdb.Model{
		Schema:             "finance_purchases",
		Table:              "posted_purchases",
		DefaultSearchField: "number",
		Fields: []pgdb.ModelField{
			&pgdb.Field[int64]{Column: "id", Required: true, HasDef: true},
			&pgdb.Field[string]{Column: "number", Required: true},
			&pgdb.Field[*string]{Column: "reference"},
			&pgdb.Field[time.Time]{Column: "datetime", Required: true},
			&pgdb.Field[int64]{Column: "transacting_party_id", Required: true},
		},
	}, "models", busNamespace, "posted_purchase")

	app.SetItem(&pgdb.Model{
		Schema:             "finance_purchases",
		Table:              "cancelled_purchases",
		DefaultSearchField: "number",
		Fields: []pgdb.ModelField{
			&pgdb.Field[int64]{Column: "id", Required: true, HasDef: true},
			&pgdb.Field[string]{Column: "number", Required: true},
			&pgdb.Field[*string]{Column: "reference"},
			&pgdb.Field[time.Time]{Column: "datetime", Required: true},
			&pgdb.Field[int64]{Column: "transacting_party_id", Required: true},
		},
	}, "models", busNamespace, "cancelled_purchase")
}
