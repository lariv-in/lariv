package lib

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/lariv-in/lariv/core"
	financeaccounts "github.com/lariv-in/lariv/plugins/finance_accounts/lib"
	financeproducts "github.com/lariv-in/lariv/plugins/finance_products/lib"
	financetaxes "github.com/lariv-in/lariv/plugins/finance_taxes/lib"
	formula "github.com/lariv-in/lariv/plugins/lariv_formula/lib"
)

// generatePostedInvoiceJournalEntryItems recomputes the journal entry a posted invoice
// would post today: the product template lines plus the taxes of every invoice line,
// exactly as postDraftInvoiceWithJE derives them.
func generatePostedInvoiceJournalEntryItems(ctx context.Context, app *core.App, tx pgx.Tx, postedID int64) (financeaccounts.GeneratedJournalEntry, error) {
	evalProd, _ := app.GetItem[financeproducts.EvaluateProductTemplateFunc]("finance_products", "services", "evaluate_template_lines")
	evalTax, _ := app.GetItem[financetaxes.EvaluateTaxFunc]("finance_taxes", "services", "evaluate_tax")

	var dt time.Time
	if err := tx.QueryRow(ctx, `SELECT datetime FROM finance_invoices.posted_invoices WHERE id = $1`, postedID).Scan(&dt); err != nil {
		return financeaccounts.GeneratedJournalEntry{}, err
	}

	type line struct {
		id        int64
		prodID    *int64
		rate, qty formula.Decimal
		vars      string
		pre       formula.Decimal
		taxIDs    []int64
	}
	rows, err := tx.Query(ctx, `
		SELECT id, product_id, rate, quantity, variable_values, pre_tax_amount
		FROM finance_invoices.posted_invoice_lines WHERE posted_invoice_id = $1 ORDER BY id`, postedID)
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
		tRows, err := tx.Query(ctx, `SELECT tax_id FROM finance_invoices.posted_invoice_line_taxes WHERE posted_invoice_line_id = $1 ORDER BY tax_id`, l.id)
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

		if l.prodID != nil && evalProd != nil {
			_, pEval, err := evalProd(ctx, *l.prodID, l.qty, l.rate, l.pre, l.vars)
			if err != nil {
				return financeaccounts.GeneratedJournalEntry{}, err
			}
			for _, el := range pEval {
				out = append(out, financeaccounts.JournalLineSpec{AccountID: el.AccountID, Amount: el.Amount})
			}
		}
		if evalTax != nil {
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
	}
	return financeaccounts.GeneratedJournalEntry{Datetime: dt, Lines: out}, nil
}
