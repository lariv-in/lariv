package lib

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lariv-in/lariv/core"
	financeaccounts "github.com/lariv-in/lariv/plugins/finance_accounts/lib"
	financecommon "github.com/lariv-in/lariv/plugins/finance_common/lib"
	financetaxes "github.com/lariv-in/lariv/plugins/finance_taxes/lib"
	financeparties "github.com/lariv-in/lariv/plugins/finance_transacting_parties/lib"
	formula "github.com/lariv-in/lariv/plugins/lariv_formula/lib"
)

// paymentFormulaSchema defines the variables exposed to payment journal entry templates.
var paymentFormulaSchema = formula.VariableSchema{
	"amount":      {Type: formula.TypeDecimal, AcceptedUnit: "None"},
	"withholding": {Type: formula.TypeDecimal, AcceptedUnit: "None"},
}

// installServices publishes suggest_payment_lines, create_payment, get_payment,
// list_customer_payments, and statement_entries under finance_payments.services.
func installServices(app *core.App) {
	app.SetItem(SuggestPaymentLinesFunc(func(ctx context.Context, amount formula.Decimal, taxIDs []int64) (int64, []financeaccounts.JournalLineSpec, error) {
		pool, err := poolFromBus(app)
		if err != nil {
			return 0, nil, err
		}
		return suggestPaymentLines(ctx, app, pool, amount, taxIDs)
	}), busNamespace, "services", "suggest_payment_lines")

	app.SetItem(CreatePaymentFunc(func(ctx context.Context, tx pgx.Tx, in CreatePaymentInput) (int64, string, error) {
		return createPaymentTx(ctx, app, tx, in)
	}), busNamespace, "services", "create_payment")

	app.SetItem(GetPaymentFunc(func(ctx context.Context, id int64) (PaymentRecord, error) {
		pool, err := poolFromBus(app)
		if err != nil {
			return PaymentRecord{}, err
		}
		var r PaymentRecord
		err = pool.QueryRow(ctx, `
			SELECT id, number, transacting_party_id, amount, datetime, journal_entry_id
			FROM finance_payments.payments WHERE id = $1`, id).
			Scan(&r.ID, &r.Number, &r.TransactingPartyID, &r.Amount, &r.Datetime, &r.JournalEntryID)
		return r, err
	}), busNamespace, "services", "get_payment")

	app.SetItem(ListCustomerPaymentsFunc(func(ctx context.Context, customerID int64, limit int) ([]PaymentRecord, error) {
		pool, err := poolFromBus(app)
		if err != nil {
			return nil, err
		}
		if limit <= 0 || limit > 200 {
			limit = 50
		}
		rows, err := pool.Query(ctx, `
			SELECT id, number, transacting_party_id, amount, datetime, journal_entry_id
			FROM finance_payments.payments WHERE transacting_party_id = $1
			ORDER BY datetime DESC, id DESC LIMIT $2`, customerID, limit)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		var out []PaymentRecord
		for rows.Next() {
			var r PaymentRecord
			if err := rows.Scan(&r.ID, &r.Number, &r.TransactingPartyID, &r.Amount, &r.Datetime, &r.JournalEntryID); err != nil {
				return nil, err
			}
			out = append(out, r)
		}
		return out, rows.Err()
	}), busNamespace, "services", "list_customer_payments")

	app.SetItem(financeparties.StatementEntriesFunc(func(ctx context.Context, customerID int64) ([]financeparties.StatementEntry, error) {
		pool, err := poolFromBus(app)
		if err != nil {
			return nil, err
		}
		rows, err := pool.Query(ctx, `
			SELECT datetime, number, amount
			FROM finance_payments.payments WHERE transacting_party_id = $1 ORDER BY datetime ASC, id ASC`, customerID)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		var out []financeparties.StatementEntry
		for rows.Next() {
			var e financeparties.StatementEntry
			if err := rows.Scan(&e.Date, &e.Number, &e.Amount); err != nil {
				return nil, err
			}
			e.Kind = financeparties.StatementPayment
			out = append(out, e)
		}
		return out, rows.Err()
	}), busNamespace, "services", "statement_entries")
}

// suggestPaymentLines evaluates optional withholding taxes and the singleton payment journal
// template using amount and withholdingTotal, appending raw withholding lines after template lines.
func suggestPaymentLines(ctx context.Context, app *core.App, pool *pgxpool.Pool, amount formula.Decimal, taxIDs []int64) (int64, []financeaccounts.JournalLineSpec, error) {
	var withholdingLines []financeaccounts.JournalLineSpec
	withholdingTotal := formula.Zero
	if len(taxIDs) > 0 {
		evalWH, ok := app.GetItem[financetaxes.EvaluateWithholdingFunc]("finance_taxes", "services", "evaluate_withholding")
		if ok && evalWH != nil {
			byTax, err := evalWH(ctx, taxIDs, amount)
			if err != nil {
				return 0, nil, err
			}
			for _, tid := range taxIDs {
				for _, l := range byTax[tid] {
					withholdingLines = append(withholdingLines, financeaccounts.JournalLineSpec{AccountID: l.AccountID, Amount: l.Amount})
					if l.Amount.Sign() > 0 {
						withholdingTotal = withholdingTotal.Add(l.Amount)
					}
				}
			}
		}
	}

	rows, err := pool.Query(ctx, `
		SELECT journal_id, account_id, formula
		FROM finance_payments.payment_journal_entry_item_templates
		WHERE payment_preferences_id = 1 ORDER BY id`)
	if err != nil {
		return 0, nil, err
	}
	defer rows.Close()
	var jid int64
	var specs []financecommon.TemplateLineSpec
	for rows.Next() {
		var j int64
		var l financecommon.TemplateLineSpec
		if err := rows.Scan(&j, &l.AccountID, &l.Formula); err != nil {
			return 0, nil, err
		}
		if jid == 0 {
			jid = j
		}
		specs = append(specs, l)
	}
	if err := rows.Err(); err != nil {
		return 0, nil, err
	}
	if len(specs) == 0 {
		return 0, nil, errors.New("payment journal template is not configured in Accounting Preferences")
	}
	vals := formula.VariableValues{
		"amount":      {Kind: formula.TypeDecimal, Value: amount, Unit: "None"},
		"withholding": {Kind: formula.TypeDecimal, Value: withholdingTotal, Unit: "None"},
	}
	eval, err := financecommon.EvaluateTemplateLines(specs, paymentFormulaSchema, vals, false)
	if err != nil {
		return 0, nil, err
	}
	var out []financeaccounts.JournalLineSpec
	for _, l := range eval {
		out = append(out, financeaccounts.JournalLineSpec{AccountID: l.AccountID, Amount: l.Amount})
	}
	out = append(out, withholdingLines...)
	return jid, out, nil
}

// createPaymentTx validates input, resolves the journal and lines, and performs a two-step
// source doc link (placeholder id=0 before inserting the payment, then update_source_doc_id)
// so the journal entry and payment cross-reference each other inside tx.
func createPaymentTx(ctx context.Context, app *core.App, tx pgx.Tx, in CreatePaymentInput) (int64, string, error) {
	if in.TransactingPartyID <= 0 {
		return 0, "", errors.New("transacting party is required")
	}
	if in.Amount.Sign() <= 0 {
		return 0, "", errors.New("payment amount must be positive")
	}
	if in.JournalID <= 0 {
		if fn, ok := app.GetItem[financeaccounts.DefaultJournalIDFunc]("finance_accounts", "services", "default_journal_id"); ok && fn != nil {
			jid, err := fn(ctx)
			if err == nil {
				in.JournalID = jid
			}
		}
	}
	if in.JournalID <= 0 {
		return 0, "", errors.New("journal is required")
	}
	if len(in.JournalLines) == 0 {
		pool, err := poolFromBus(app)
		if err != nil {
			return 0, "", err
		}
		jid, lines, err := suggestPaymentLines(ctx, app, pool, in.Amount, in.TaxIDs)
		if err != nil {
			return 0, "", err
		}
		if in.JournalID <= 0 {
			in.JournalID = jid
		}
		in.JournalLines = lines
	}

	createSD, ok := app.GetItem[financeaccounts.CreateSourceDocFunc]("finance_accounts", "services", "create_source_doc")
	if !ok || createSD == nil {
		return 0, "", errors.New("finance_accounts.services.create_source_doc not available")
	}
	insertJE, ok := app.GetItem[financeaccounts.InsertJournalEntryFunc]("finance_accounts", "services", "insert_journal_entry")
	if !ok || insertJE == nil {
		return 0, "", errors.New("finance_accounts.services.insert_journal_entry not available")
	}
	updateSD, ok := app.GetItem[financeaccounts.UpdateSourceDocIDFunc]("finance_accounts", "services", "update_source_doc_id")
	if !ok || updateSD == nil {
		return 0, "", errors.New("finance_accounts.services.update_source_doc_id not available")
	}

	sdID, err := createSD(ctx, tx, PaymentSourceDocType, 0)
	if err != nil {
		return 0, "", err
	}
	jeID, _, err := insertJE(ctx, tx, in.Datetime, sdID, in.JournalID, in.JournalLines)
	if err != nil {
		return 0, "", err
	}

	var fmtStr string
	if err := tx.QueryRow(ctx, `SELECT COALESCE(NULLIF(payment_number_format, ''), $1) FROM finance_payments.payment_preferences WHERE id = 1`, defaultPaymentNumFmt).Scan(&fmtStr); err != nil {
		if !errors.Is(err, pgx.ErrNoRows) {
			return 0, "", err
		}
		fmtStr = defaultPaymentNumFmt
	}
	var seq int64
	if err := tx.QueryRow(ctx, `SELECT nextval('finance_payments.payment_number_seq')`).Scan(&seq); err != nil {
		return 0, "", err
	}
	num, err := financecommon.RenderNumberTemplate(fmtStr, financecommon.NewNumberTemplateData(seq, in.Datetime, "PAY"))
	if err != nil {
		return 0, "", err
	}

	var payID int64
	if err := tx.QueryRow(ctx, `
		INSERT INTO finance_payments.payments (created_at, updated_at, transacting_party_id, amount, datetime, number, journal_entry_id)
		VALUES (now(), now(), $1, $2, $3, $4, $5) RETURNING id`,
		in.TransactingPartyID, in.Amount.NumericValue(), in.Datetime, num, jeID,
	).Scan(&payID); err != nil {
		return 0, "", err
	}
	for _, tid := range in.TaxIDs {
		if _, err := tx.Exec(ctx, `INSERT INTO finance_payments.payment_taxes (payment_id, tax_id) VALUES ($1, $2) ON CONFLICT DO NOTHING`, payID, tid); err != nil {
			return 0, "", err
		}
	}
	if err := updateSD(ctx, tx, sdID, payID); err != nil {
		return 0, "", err
	}
	return payID, num, nil
}

// poolFromBus retrieves the shared PostgreSQL pool stored at db.pg.
func poolFromBus(app *core.App) (*pgxpool.Pool, error) {
	pool, ok := app.GetItem[*pgxpool.Pool]("db", "pg")
	if !ok || pool == nil {
		return nil, errors.New("db.pg not found in the app bus; is lariv.pgdb installed?")
	}
	return pool, nil
}
