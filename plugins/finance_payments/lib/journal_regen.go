package lib

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/lariv-in/lariv/core"
	financeaccounts "github.com/lariv-in/lariv/plugins/finance_accounts/lib"
	formula "github.com/lariv-in/lariv/plugins/lariv_formula/lib"
)

// generatePaymentJournalEntryItems recomputes the journal entry of a payment from its
// amount and withholding taxes using the configured payment journal template.
// It queries the template via poolFromBus (not tx) while reading payment and tax rows from tx.
func generatePaymentJournalEntryItems(ctx context.Context, app *core.App, tx pgx.Tx, paymentID int64) (financeaccounts.GeneratedJournalEntry, error) {
	var amount formula.Decimal
	var dt time.Time
	if err := tx.QueryRow(ctx, `SELECT amount, datetime FROM finance_payments.payments WHERE id = $1`, paymentID).Scan(&amount, &dt); err != nil {
		return financeaccounts.GeneratedJournalEntry{}, err
	}
	rows, err := tx.Query(ctx, `SELECT tax_id FROM finance_payments.payment_taxes WHERE payment_id = $1 ORDER BY tax_id`, paymentID)
	if err != nil {
		return financeaccounts.GeneratedJournalEntry{}, err
	}
	var taxIDs []int64
	for rows.Next() {
		var tid int64
		if err := rows.Scan(&tid); err != nil {
			rows.Close()
			return financeaccounts.GeneratedJournalEntry{}, err
		}
		taxIDs = append(taxIDs, tid)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return financeaccounts.GeneratedJournalEntry{}, err
	}
	pool, err := poolFromBus(app)
	if err != nil {
		return financeaccounts.GeneratedJournalEntry{}, err
	}
	_, lines, err := suggestPaymentLines(ctx, app, pool, amount, taxIDs)
	if err != nil {
		return financeaccounts.GeneratedJournalEntry{}, err
	}
	return financeaccounts.GeneratedJournalEntry{Datetime: dt, Lines: lines}, nil
}
