package lib

import (
	"time"

	"github.com/lariv-in/lariv/core"
	pgdb "github.com/lariv-in/lariv/plugins/pgdb/lib"
)

// invoiceModelKeys lists the invoice tabs; each has a search model with every column of its table.
var invoiceModelKeys = []string{"quotation", "draft", "posted", "cancelled"}

func installModels(app *core.App) {
	for _, key := range invoiceModelKeys {
		app.SetItem(invoiceSearchModel(app, key), "models", busNamespace, key)
	}
}

// invoiceSearchModel is invoiceModel with relations to the transacting party and bank account models
// found on app's bus, so Lucene queries traverse them: transacting_party.company.name:acme,
// bank_account.name:hdfc. A relation whose model is not registered is left out.
func invoiceSearchModel(app *core.App, key string) *pgdb.Model {
	return buildInvoiceModel(app, key)
}

// remoteModel returns the model registered under key on app's bus, with its id field.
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

// invoiceModel is the Lucene and plain-text search model of one invoice tab. It lists every column of
// the tab's table so field queries and autocomplete reach all of them.
func invoiceModel(key string) *pgdb.Model {
	return buildInvoiceModel(nil, key)
}

func buildInvoiceModel(app *core.App, key string) *pgdb.Model {
	bankAccountID := &pgdb.Field[*int64]{Column: "bank_account_id"}
	partyID := &pgdb.Field[int64]{Column: "transacting_party_id", Required: true}
	if remote, id := remoteModel(app, "bank_account"); remote != nil {
		bankAccountID.WithConstraints(pgdb.ManyToOne{ConstraintName: "bank_account", Remote: remote, RemoteField: id})
	}
	if remote, id := remoteModel(app, "transacting_party"); remote != nil {
		partyID.WithConstraints(pgdb.ManyToOne{ConstraintName: "transacting_party", Remote: remote, RemoteField: id})
	}
	table := invoiceTable(key)
	fields := []pgdb.ModelField{
		&pgdb.Field[int64]{Column: "id", Required: true, HasDef: true},
		&pgdb.Field[*time.Time]{Column: "created_at"},
		&pgdb.Field[*time.Time]{Column: "updated_at"},
	}
	switch key {
	case "posted":
		fields = append(fields, &pgdb.Field[*time.Time]{Column: "posted_at"})
	case "cancelled":
		fields = append(fields,
			&pgdb.Field[int64]{Column: "posted_invoice_id", Required: true},
			&pgdb.Field[*time.Time]{Column: "posted_at"},
			&pgdb.Field[*time.Time]{Column: "cancelled_at"},
		)
	}
	fields = append(fields,
		&pgdb.Field[*string]{Column: "number"},
		&pgdb.Field[string]{Column: "status", Required: true, HasDef: true, Expression: "status::text"},
		&pgdb.Field[[][2]string]{Column: "references", Type: "jsonb", JSONSchema: []string{"[any][0]", "[any][1]"}},
		&pgdb.Field[*string]{Column: "payment_reference"},
		bankAccountID,
		&pgdb.Field[*string]{Column: "remarks"},
	)
	switch key {
	case "posted":
		fields = append(fields, &pgdb.Field[int64]{Column: "journal_id", Required: true})
	case "cancelled":
		fields = append(fields,
			&pgdb.Field[int64]{Column: "credit_note_id", Required: true},
			&pgdb.Field[int64]{Column: "journal_id", Required: true},
		)
	}
	fields = append(fields,
		&pgdb.Field[time.Time]{Column: "datetime", Required: true},
		&pgdb.Field[*time.Time]{Column: "delivery_date"},
		partyID,
	)
	switch key {
	case "quotation":
		fields = append(fields, &pgdb.Field[*int64]{Column: "quotation_payment_term_id"})
	case "draft":
		fields = append(fields, &pgdb.Field[*int64]{Column: "draft_payment_term_id"})
	case "posted":
		fields = append(fields,
			&pgdb.Field[int64]{Column: "journal_entry_id", Required: true},
			&pgdb.Field[*int64]{Column: "posted_payment_term_id"},
			&pgdb.Field[bool]{
				Column: "is_overdue",
				Expression: `(
					"finance_invoices"."posted_invoices"."status" <> 'Paid'::finance_invoices.invoice_status
					AND EXISTS (
						SELECT 1 FROM finance_invoices.posted_payment_term_lines ptl
						WHERE ptl.posted_payment_term_id = "finance_invoices"."posted_invoices"."posted_payment_term_id"
					)
					AND now() > (
						SELECT MAX(ptl.due_date)::timestamptz
						FROM finance_invoices.posted_payment_term_lines ptl
						WHERE ptl.posted_payment_term_id = "finance_invoices"."posted_invoices"."posted_payment_term_id"
					)
				)`,
			},
		)
	case "cancelled":
		fields = append(fields, &pgdb.Field[*int64]{Column: "posted_payment_term_id"})
	}
	return &pgdb.Model{
		Schema:             "finance_invoices",
		Table:              table,
		DefaultSearchField: "number",
		Fields:             fields,
	}
}

// invoiceTable is the table behind an invoice tab key.
func invoiceTable(key string) string {
	switch key {
	case "quotation":
		return "quotation_invoices"
	case "posted":
		return "posted_invoices"
	case "cancelled":
		return "cancelled_invoices"
	default:
		return "draft_invoices"
	}
}
