package lib

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lariv-in/lariv/core"
	financecommon "github.com/lariv-in/lariv/plugins/finance_common/lib"
	formula "github.com/lariv-in/lariv/plugins/lariv_formula/lib"
)

// Status strings of InvoiceRow, matching the Rust site invoice table.
const (
	// InvoiceStatusDraft indicates an unposted draft invoice.
	InvoiceStatusDraft = "Draft"
	// InvoiceStatusPosted indicates a posted invoice with no payments and no cancellation.
	InvoiceStatusPosted = "Posted"
	// InvoiceStatusPartial indicates a posted invoice with status 'Partially Paid'.
	InvoiceStatusPartial = "Partial"
	// InvoiceStatusPaid indicates a posted invoice with status 'Paid'.
	InvoiceStatusPaid = "Paid"
	// InvoiceStatusCancelled indicates a posted invoice with a matching cancelled_invoices row.
	InvoiceStatusCancelled = "Cancelled"
)

func installLoadInvoiceRows(app *core.App) {
	app.SetItem(LoadInvoiceRowsFunc(loadInvoiceRows), busNamespace, "services", "load_invoice_rows")
}

// invoiceDocTables names the tables behind one kind of invoice document.
type invoiceDocTables struct {
	header, lines, lineFK, lineTaxes, lineTaxFK, headerTaxes, headerFK string
}

var (
	draftDocTables = invoiceDocTables{
		header: "finance_invoices.draft_invoices", lines: "finance_invoices.draft_invoice_lines", lineFK: "draft_invoice_id",
		lineTaxes: "finance_invoices.draft_invoice_line_taxes", lineTaxFK: "draft_invoice_line_id",
		headerTaxes: "finance_invoices.draft_invoice_taxes", headerFK: "draft_invoice_id",
	}
	postedDocTables = invoiceDocTables{
		header: "finance_invoices.posted_invoices", lines: "finance_invoices.posted_invoice_lines", lineFK: "posted_invoice_id",
		lineTaxes: "finance_invoices.posted_invoice_line_taxes", lineTaxFK: "posted_invoice_line_id",
		headerTaxes: "finance_invoices.posted_invoice_taxes", headerFK: "posted_invoice_id",
	}
	cancelledDocTables = invoiceDocTables{
		header: "finance_invoices.cancelled_invoices", lines: "finance_invoices.cancelled_invoice_lines", lineFK: "cancelled_invoice_id",
		lineTaxes: "finance_invoices.cancelled_invoice_line_taxes", lineTaxFK: "cancelled_invoice_line_id",
		headerTaxes: "finance_invoices.cancelled_invoice_taxes", headerFK: "cancelled_invoice_id",
	}
)

// invoiceDocFacts is what one document row contributes to an InvoiceRow.
type invoiceDocFacts struct {
	number       string
	status       string
	datetime     time.Time
	deliveryDate *time.Time
	partyID      int64
	untaxed      formula.Decimal
	total        formula.Decimal
	productIDs   []int64
}

// loadDocFacts loads the header, amounts and product ids of the documents with ids, by id.
func loadDocFacts(ctx context.Context, pool *pgxpool.Pool, t invoiceDocTables, ids []int64) (map[int64]invoiceDocFacts, error) {
	out := make(map[int64]invoiceDocFacts, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	total := financecommon.GrandTotalSQLExpr("d", t.lines, t.lineFK, t.lineTaxes, t.lineTaxFK, t.headerTaxes, t.headerFK)
	rows, err := pool.Query(ctx, fmt.Sprintf(`
		SELECT d.id, COALESCE(NULLIF(d.number, ''), '#' || d.id::text), d.status::text, d.datetime, d.delivery_date, d.transacting_party_id,
		       COALESCE(SUM(l.pre_tax_amount), 0), %s
		FROM %s d
		LEFT JOIN %s l ON l.%s = d.id
		WHERE d.id = ANY($1)
		GROUP BY d.id`, total, t.header, t.lines, t.lineFK), ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var f invoiceDocFacts
		if err := rows.Scan(&id, &f.number, &f.status, &f.datetime, &f.deliveryDate, &f.partyID, &f.untaxed, &f.total); err != nil {
			return nil, err
		}
		out[id] = f
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()

	prows, err := pool.Query(ctx, fmt.Sprintf(`SELECT %s, product_id FROM %s WHERE %s = ANY($1) AND product_id IS NOT NULL ORDER BY id`, t.lineFK, t.lines, t.lineFK), ids)
	if err != nil {
		return nil, err
	}
	defer prows.Close()
	for prows.Next() {
		var docID, productID int64
		if err := prows.Scan(&docID, &productID); err != nil {
			return nil, err
		}
		f := out[docID]
		f.productIDs = append(f.productIDs, productID)
		out[docID] = f
	}
	return out, prows.Err()
}

// loadInvoiceRows implements LoadInvoiceRowsFunc.
func loadInvoiceRows(ctx context.Context, pool *pgxpool.Pool, refs []InvoiceRef) ([]InvoiceRow, error) {
	if len(refs) == 0 {
		return nil, nil
	}
	var draftIDs, postedIDs []int64
	for _, r := range refs {
		switch r.Kind {
		case KindDraft:
			draftIDs = append(draftIDs, r.ID)
		case KindPosted:
			postedIDs = append(postedIDs, r.ID)
		default:
			return nil, fmt.Errorf("load invoice rows: unsupported invoice kind %q", r.Kind)
		}
	}
	drafts, err := loadDocFacts(ctx, pool, draftDocTables, draftIDs)
	if err != nil {
		return nil, err
	}
	posted, err := loadDocFacts(ctx, pool, postedDocTables, postedIDs)
	if err != nil {
		return nil, err
	}

	cancelledByPosted := map[int64]int64{}
	var cancelledIDs []int64
	if len(postedIDs) > 0 {
		crows, err := pool.Query(ctx, `SELECT posted_invoice_id, id FROM finance_invoices.cancelled_invoices WHERE posted_invoice_id = ANY($1)`, postedIDs)
		if err != nil {
			return nil, err
		}
		defer crows.Close()
		for crows.Next() {
			var postedID, cancelledID int64
			if err := crows.Scan(&postedID, &cancelledID); err != nil {
				return nil, err
			}
			cancelledByPosted[postedID] = cancelledID
			cancelledIDs = append(cancelledIDs, cancelledID)
		}
		if err := crows.Err(); err != nil {
			return nil, err
		}
		crows.Close()
	}
	cancelled, err := loadDocFacts(ctx, pool, cancelledDocTables, cancelledIDs)
	if err != nil {
		return nil, err
	}

	out := make([]InvoiceRow, 0, len(refs))
	for _, ref := range refs {
		row := InvoiceRow{Ref: ref}
		var f invoiceDocFacts
		var ok bool
		if ref.Kind == KindDraft {
			if f, ok = drafts[ref.ID]; !ok {
				continue
			}
			row.Status = InvoiceStatusDraft
		} else {
			if f, ok = posted[ref.ID]; !ok {
				continue
			}
			row.Status = InvoiceStatusPosted
			if cid, isCancelled := cancelledByPosted[ref.ID]; isCancelled {
				cf := cancelled[cid]
				cf.number = cmpNonEmpty(cf.number, f.number)
				f = cf
				row.Status = InvoiceStatusCancelled
				id := cid
				row.CancelledID = &id
			} else {
				row.OpenBalance = f.total
				switch f.status {
				case StatusPaid:
					row.Status = InvoiceStatusPaid
					row.OpenBalance = formula.Zero
				case StatusPartiallyPaid:
					row.Status = InvoiceStatusPartial
				}
			}
		}
		row.Number = f.number
		row.Datetime = f.datetime
		row.DeliveryDate = f.deliveryDate
		row.TransactingPartyID = f.partyID
		row.Untaxed = f.untaxed
		row.Total = f.total
		row.Tax = f.total.Sub(f.untaxed)
		row.ProductIDs = f.productIDs
		out = append(out, row)
	}
	return out, nil
}

func cmpNonEmpty(a, b string) string {
	if a != "" {
		return a
	}
	return b
}
