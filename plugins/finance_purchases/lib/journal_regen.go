package lib

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/lariv-in/lariv/core"
	financeaccounts "github.com/lariv-in/lariv/plugins/finance_accounts/lib"
	financeproducts "github.com/lariv-in/lariv/plugins/finance_products/lib"
	financetaxes "github.com/lariv-in/lariv/plugins/finance_taxes/lib"
	formula "github.com/lariv-in/lariv/plugins/lariv_formula/lib"
)

// generatePostedPurchaseJournalEntryItems recomputes the journal entry a posted purchase
// would post today: the product template lines plus the taxes of every purchase line,
// exactly as postDraftPurchaseWithJE derives them.
func generatePostedPurchaseJournalEntryItems(ctx context.Context, app *core.App, tx pgx.Tx, postedID int64) (financeaccounts.GeneratedJournalEntry, error) {
	evalProd, ok := app.GetItem[financeproducts.EvaluateProductTemplateFunc]("finance_products", "services", "evaluate_template_lines")
	if !ok || evalProd == nil {
		return financeaccounts.GeneratedJournalEntry{}, errors.New("finance_products.services.evaluate_template_lines not available")
	}
	evalTax, ok := app.GetItem[financetaxes.EvaluateTaxFunc]("finance_taxes", "services", "evaluate_tax")
	if !ok || evalTax == nil {
		return financeaccounts.GeneratedJournalEntry{}, errors.New("finance_taxes.services.evaluate_tax not available")
	}

	var dt time.Time
	if err := tx.QueryRow(ctx, `SELECT datetime FROM finance_purchases.posted_purchases WHERE id = $1`, postedID).Scan(&dt); err != nil {
		return financeaccounts.GeneratedJournalEntry{}, err
	}

	type line struct {
		id             int64
		prodID         *int64
		rate, qty, pre formula.Decimal
		vars           string
		taxIDs         []int64
	}
	rows, err := tx.Query(ctx, `
		SELECT id, product_id, rate, quantity, variable_values, pre_tax_amount
		FROM finance_purchases.posted_purchase_lines WHERE posted_purchase_id = $1 ORDER BY id`, postedID)
	if err != nil {
		return financeaccounts.GeneratedJournalEntry{}, err
	}
	var lines []line
	for rows.Next() {
		var l line
		if err := rows.Scan(&l.id, &l.prodID, &l.rate, &l.qty, &l.vars, &l.pre); err != nil {
			rows.Close()
			return financeaccounts.GeneratedJournalEntry{}, err
		}
		lines = append(lines, l)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return financeaccounts.GeneratedJournalEntry{}, err
	}

	var out []financeaccounts.JournalLineSpec
	for i := range lines {
		l := &lines[i]
		tRows, err := tx.Query(ctx, `SELECT tax_id FROM finance_purchases.posted_purchase_line_taxes WHERE posted_purchase_line_id = $1 ORDER BY tax_id`, l.id)
		if err != nil {
			return financeaccounts.GeneratedJournalEntry{}, err
		}
		for tRows.Next() {
			var tid int64
			if err := tRows.Scan(&tid); err != nil {
				tRows.Close()
				return financeaccounts.GeneratedJournalEntry{}, err
			}
			l.taxIDs = append(l.taxIDs, tid)
		}
		tRows.Close()
		if err := tRows.Err(); err != nil {
			return financeaccounts.GeneratedJournalEntry{}, err
		}

		if l.prodID != nil {
			_, pEval, err := evalProd(ctx, *l.prodID, l.qty, l.rate, l.pre, l.vars)
			if err != nil {
				return financeaccounts.GeneratedJournalEntry{}, err
			}
			for _, el := range pEval {
				out = append(out, financeaccounts.JournalLineSpec{AccountID: el.AccountID, Amount: el.Amount})
			}
		}
		for _, tid := range l.taxIDs {
			_, tEval, err := evalTax(ctx, tid, l.pre)
			if err != nil {
				return financeaccounts.GeneratedJournalEntry{}, err
			}
			for _, el := range tEval {
				out = append(out, financeaccounts.JournalLineSpec{AccountID: el.AccountID, Amount: el.Amount})
			}
		}
	}
	return financeaccounts.GeneratedJournalEntry{Datetime: dt, Lines: out}, nil
}

// generatePurchaseReversalJournalEntryItems recomputes the reversing entry of a cancelled
// purchase: the current items of the posted purchase's entry, negated. The reversal keeps
// the datetime of its existing entry.
func generatePurchaseReversalJournalEntryItems(ctx context.Context, tx pgx.Tx, cancelledID int64) (financeaccounts.GeneratedJournalEntry, error) {
	var originalEntryID int64
	var dt time.Time
	err := tx.QueryRow(ctx, `
		SELECT p.journal_entry_id, je.datetime
		FROM finance_purchases.cancelled_purchases c
		JOIN finance_purchases.posted_purchases p ON p.id = c.posted_purchase_id
		JOIN finance_accounts.journal_entries je ON je.id = c.reversed_journal_entry_id
		WHERE c.id = $1`, cancelledID).Scan(&originalEntryID, &dt)
	if err != nil {
		return financeaccounts.GeneratedJournalEntry{}, err
	}
	lines, err := financeaccounts.ReversedJournalLines(ctx, tx, originalEntryID)
	if err != nil {
		return financeaccounts.GeneratedJournalEntry{}, err
	}
	return financeaccounts.GeneratedJournalEntry{Datetime: dt, Lines: lines}, nil
}
