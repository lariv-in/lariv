package lib

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	financeinvoices "github.com/lariv-in/lariv/plugins/finance_invoices/lib"
)

// invoiceHeaderTable is the finance_invoices header for an invoice lifecycle kind.
func invoiceHeaderTable(kind financeinvoices.DetailKind) (string, bool) {
	switch kind {
	case financeinvoices.KindQuotation:
		return "quotation_invoices", true
	case financeinvoices.KindDraft:
		return "draft_invoices", true
	case financeinvoices.KindPosted:
		return "posted_invoices", true
	case financeinvoices.KindCancelled:
		return "cancelled_invoices", true
	default:
		return "", false
	}
}

// invoiceJobCopySQL copies job_id from the source header onto the new header.
// Table names come only from invoiceHeaderTable.
func invoiceJobCopySQL(fromKind, toKind financeinvoices.DetailKind) (string, bool) {
	src, okSrc := invoiceHeaderTable(fromKind)
	dst, okDst := invoiceHeaderTable(toKind)
	if !okSrc || !okDst {
		return "", false
	}
	return `UPDATE finance_invoices.` + dst + ` AS dst
SET job_id = src.job_id
FROM finance_invoices.` + src + ` AS src
WHERE dst.id = $2 AND src.id = $1`, true
}

func copyInvoiceJobIDTx(ctx context.Context, tx pgx.Tx, fromKind financeinvoices.DetailKind, fromID int64, toKind financeinvoices.DetailKind, toID int64) error {
	stmt, ok := invoiceJobCopySQL(fromKind, toKind)
	if !ok {
		return fmt.Errorf("job_tracker: unknown invoice transition %q -> %q", fromKind, toKind)
	}
	_, err := tx.Exec(ctx, stmt, fromID, toID)
	return err
}
