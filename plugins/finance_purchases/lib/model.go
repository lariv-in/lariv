package lib

import (
	"time"

	"github.com/lariv-in/lariv/core"
	pgdb "github.com/lariv-in/lariv/plugins/pgdb/lib"
)

// purchaseModelKeys lists the purchase tabs; each has a search model with every column of its table.
var purchaseModelKeys = []string{"draft_purchase", "posted_purchase", "cancelled_purchase"}

func installModels(app *core.App) {
	for _, key := range purchaseModelKeys {
		app.SetItem(purchaseSearchModel(app, key), "models", busNamespace, key)
	}
}

// remoteModel looks up a models.lariv.<key> target and its id field so purchase search
// models can attach ManyToOne constraints when sibling plugins are installed.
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

func purchaseSearchModel(app *core.App, key string) *pgdb.Model {
	return buildPurchaseModel(app, key)
}

// purchaseModel is the Lucene and plain-text search model of one purchase tab. It lists every column
// of the tab's table so field queries and autocomplete reach all of them.
func purchaseModel(key string) *pgdb.Model {
	return buildPurchaseModel(nil, key)
}

func buildPurchaseModel(app *core.App, key string) *pgdb.Model {
	bankAccountID := &pgdb.Field[*int64]{Column: "bank_account_id"}
	partyID := &pgdb.Field[int64]{Column: "transacting_party_id", Required: true}
	if remote, id := remoteModel(app, "bank_account"); remote != nil {
		bankAccountID.WithConstraints(pgdb.ManyToOne{ConstraintName: "bank_account", Remote: remote, RemoteField: id})
	}
	if remote, id := remoteModel(app, "transacting_party"); remote != nil {
		partyID.WithConstraints(pgdb.ManyToOne{ConstraintName: "transacting_party", Remote: remote, RemoteField: id})
	}
	fields := []pgdb.ModelField{
		&pgdb.Field[int64]{Column: "id", Required: true, HasDef: true},
		&pgdb.Field[*time.Time]{Column: "created_at"},
		&pgdb.Field[*time.Time]{Column: "updated_at"},
	}
	switch key {
	case "posted_purchase":
		fields = append(fields,
			&pgdb.Field[int64]{Column: "draft_purchase_id", Required: true},
			&pgdb.Field[*time.Time]{Column: "posted_at"},
		)
	case "cancelled_purchase":
		fields = append(fields,
			&pgdb.Field[int64]{Column: "posted_purchase_id", Required: true},
			&pgdb.Field[*time.Time]{Column: "posted_at"},
			&pgdb.Field[*time.Time]{Column: "cancelled_at"},
		)
	}
	fields = append(fields, &pgdb.Field[string]{Column: "internal_number", Required: true})
	numberRequired := key != "draft_purchase"
	if numberRequired {
		fields = append(fields, &pgdb.Field[string]{Column: "number", Required: true})
	} else {
		fields = append(fields, &pgdb.Field[*string]{Column: "number"})
	}
	fields = append(fields,
		&pgdb.Field[[][2]string]{Column: "references", Type: "jsonb", JSONSchema: []string{"[any][0]", "[any][1]"}},
		&pgdb.Field[*string]{Column: "payment_reference"},
		bankAccountID,
		&pgdb.Field[*int64]{Column: "vnode_id"},
		&pgdb.Field[*string]{Column: "remarks"},
	)
	switch key {
	case "posted_purchase":
		fields = append(fields, &pgdb.Field[int64]{Column: "journal_id", Required: true})
	case "cancelled_purchase":
		fields = append(fields,
			&pgdb.Field[int64]{Column: "journal_id", Required: true},
			&pgdb.Field[int64]{Column: "reversed_journal_entry_id", Required: true},
			&pgdb.Field[*string]{Column: "reason"},
		)
	}
	fields = append(fields,
		&pgdb.Field[time.Time]{Column: "datetime", Required: true},
		&pgdb.Field[*time.Time]{Column: "delivery_date"},
		partyID,
	)
	switch key {
	case "draft_purchase":
		fields = append(fields, &pgdb.Field[*int64]{Column: "draft_payment_term_id"})
	case "posted_purchase":
		fields = append(fields,
			&pgdb.Field[int64]{Column: "journal_entry_id", Required: true},
			&pgdb.Field[*int64]{Column: "posted_payment_term_id"},
		)
	case "cancelled_purchase":
		fields = append(fields, &pgdb.Field[*int64]{Column: "posted_payment_term_id"})
	}
	return &pgdb.Model{
		Schema:             "finance_purchases",
		Table:              purchaseTable(key),
		DefaultSearchField: "internal_number",
		Fields:             fields,
	}
}

// purchaseTable is the table behind a purchase tab key.
func purchaseTable(key string) string {
	switch key {
	case "posted_purchase":
		return "posted_purchases"
	case "cancelled_purchase":
		return "cancelled_purchases"
	default:
		return "draft_purchases"
	}
}
