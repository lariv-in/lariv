package lib

import (
	"time"

	"github.com/lariv-in/lariv/core"
	pgdb "github.com/lariv-in/lariv/plugins/pgdb/lib"
)

// installModels registers the payments model the list search evaluates Lucene queries against.
func installModels(app *core.App) {
	app.SetItem(paymentSearchModel(app), "models", busNamespace, "payment")
}

// remoteModel looks up a shared lariv.* pgdb model and its id field for optional FK search constraints.
func remoteModel(app *core.App, key string) (*pgdb.Model, pgdb.ModelField) {
	if app == nil {
		return nil, nil
	}
	remote, ok := app.GetItem[*pgdb.Model]("models", "lariv", key)
	if !ok || remote == nil {
		return nil, nil
	}
	id, ok := remote.Field("id")
	if !ok || id == nil {
		return nil, nil
	}
	return remote, id
}

// paymentSearchModel builds the payments pgdb.Model linked to models.lariv.transacting_party when available.
func paymentSearchModel(app *core.App) *pgdb.Model {
	return buildPaymentModel(app)
}

// paymentModel is the search model of finance_payments.payments, with every column of the table.
func paymentModel() *pgdb.Model {
	return buildPaymentModel(nil)
}

func buildPaymentModel(app *core.App) *pgdb.Model {
	partyID := &pgdb.Field[int64]{Column: "transacting_party_id", Required: true}
	if remote, id := remoteModel(app, "transacting_party"); remote != nil {
		partyID.WithConstraints(pgdb.ManyToOne{ConstraintName: "transacting_party", Remote: remote, RemoteField: id})
	}
	return &pgdb.Model{
		Schema:             "finance_payments",
		Table:              "payments",
		DefaultSearchField: "number",
		Fields: []pgdb.ModelField{
			&pgdb.Field[int64]{Column: "id", Required: true, HasDef: true},
			&pgdb.Field[*time.Time]{Column: "created_at"},
			&pgdb.Field[*time.Time]{Column: "updated_at"},
			partyID,
			&pgdb.Field[float64]{Column: "amount", Required: true},
			&pgdb.Field[time.Time]{Column: "datetime", Required: true},
			&pgdb.Field[string]{Column: "number", Required: true},
			&pgdb.Field[int64]{Column: "journal_entry_id", Required: true},
		},
	}
}
