package lib

import (
	"bytes"
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lariv-in/lariv/core"
	financecommon "github.com/lariv-in/lariv/plugins/finance_common/lib"
	customer "github.com/lariv-in/lariv/plugins/transacting_party/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
	"github.com/xuri/excelize/v2"
)

type exportInvoiceRow struct {
	Number           string
	Customer         string
	Date             string
	DeliveryDate     string
	Reference        string
	EWayBillNumber   string
	PaymentReference string
	BankAccount      string
	Remarks          string
	Total            string
}

type exportLineRow struct {
	InvoiceNumber string
	Product       string
	HSN           string
	Quantity      string
	QtyKind       string
	QtyUnit       string
	Rate          string
	PreTax        string
	Remarks       string
}

// buildPostedInvoicesXLSX builds a workbook containing every posted invoice and
// its lines. The workbook has two sheets: "Invoices" mirrors the posted
// invoices table and "Lines" lists all line items across those invoices.
func buildPostedInvoicesXLSX(ctx context.Context, app *core.App, pool *pgxpool.Pool) ([]byte, error) {
	invoices, err := loadPostedInvoicesForExport(ctx, app, pool)
	if err != nil {
		return nil, err
	}
	lines, err := loadPostedInvoiceLinesForExport(ctx, pool)
	if err != nil {
		return nil, err
	}
	return writePostedInvoicesWorkbook(invoices, lines)
}

func writePostedInvoicesWorkbook(invoices []exportInvoiceRow, lines []exportLineRow) ([]byte, error) {
	f := excelize.NewFile()
	defer func() { _ = f.Close() }()
	_ = f.SetSheetName("Sheet1", "Invoices")
	writeExportSheet(f, "Invoices",
		[]string{"Number", "Transacting party", "Date", "Delivery Date", "Reference", "E-Way Bill", "Payment Ref", "Bank Account", "Remarks", "Total"},
		func(r exportInvoiceRow) []string {
			return []string{r.Number, r.Customer, r.Date, r.DeliveryDate, r.Reference, r.EWayBillNumber, r.PaymentReference, r.BankAccount, r.Remarks, r.Total}
		}, invoices)

	f.NewSheet("Lines")
	writeExportSheet(f, "Lines",
		[]string{"Invoice Number", "Product", "HSN/SAC", "Quantity", "Quantity Kind", "Quantity Unit", "Rate", "Pre-tax Amount", "Remarks"},
		func(r exportLineRow) []string {
			return []string{r.InvoiceNumber, r.Product, r.HSN, r.Quantity, r.QtyKind, r.QtyUnit, r.Rate, r.PreTax, r.Remarks}
		}, lines)

	var buf bytes.Buffer
	if err := f.Write(&buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func writeExportSheet[T any](f *excelize.File, sheet string, headers []string, values func(T) []string, rows []T) {
	for i, h := range headers {
		cell, _ := excelize.CoordinatesToCellName(i+1, 1)
		_ = f.SetCellValue(sheet, cell, h)
	}
	for idx, row := range rows {
		for i, v := range values(row) {
			cell, _ := excelize.CoordinatesToCellName(i+1, idx+2)
			_ = f.SetCellValue(sheet, cell, v)
		}
	}
}

func loadPostedInvoicesForExport(ctx context.Context, app *core.App, pool *pgxpool.Pool) ([]exportInvoiceRow, error) {
	totalExpr := financecommon.GrandTotalSQLExpr("p",
		"finance_invoices.posted_invoice_lines", "posted_invoice_id",
		"finance_invoices.posted_invoice_line_taxes", "posted_invoice_line_id",
		"finance_invoices.posted_invoice_taxes", "posted_invoice_id")
	q := fmt.Sprintf(`SELECT p.id, p.number, p.transacting_party_id, p.datetime, p.delivery_date,
		COALESCE(p.reference, ''), COALESCE(p.eway_bill_number, ''), COALESCE(p.payment_reference, ''),
		MAX(COALESCE(ba.name, '')), MAX(COALESCE(ba.account_number, '')), MAX(COALESCE(bk.bank_name, '')),
		COALESCE(p.remarks, ''), %s
		FROM finance_invoices.posted_invoices p
		LEFT JOIN finance_invoices.posted_invoice_lines l ON l.posted_invoice_id = p.id
		LEFT JOIN bank_accounts.bank_accounts ba ON ba.id = p.bank_account_id LEFT JOIN bank_accounts.banks bk ON bk.ifsc = ba.ifsc_code
		WHERE NOT EXISTS (SELECT 1 FROM finance_invoices.cancelled_invoices c WHERE c.posted_invoice_id = p.id)
		GROUP BY p.id ORDER BY p.datetime DESC, p.id DESC`, totalExpr)
	rows, err := pool.Query(ctx, q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []exportInvoiceRow
	for rows.Next() {
		var id, cid int64
		var number, ref, eway, payRef, remarks, total string
		var dt time.Time
		var deliveryDate *time.Time
		var baName, baNum, baBank string
		if err := rows.Scan(&id, &number, &cid, &dt, &deliveryDate, &ref, &eway, &payRef, &baName, &baNum, &baBank, &remarks, &total); err != nil {
			return nil, err
		}
		deliveryStr := ""
		if deliveryDate != nil {
			deliveryStr = deliveryDate.Format("2006-01-02")
		}
		out = append(out, exportInvoiceRow{
			Number:           number,
			Customer:         transactingPartyLabelCtx(app, ctx, cid),
			Date:             dt.In(usersLib.Location(app, ctx)).Format("2006-01-02"),
			DeliveryDate:     deliveryStr,
			Reference:        ref,
			EWayBillNumber:   eway,
			PaymentReference: payRef,
			BankAccount:      financecommon.FormatBankAccountLabel(baName, baNum, baBank),
			Remarks:          remarks,
			Total:            total,
		})
	}
	return out, rows.Err()
}

func loadPostedInvoiceLinesForExport(ctx context.Context, pool *pgxpool.Pool) ([]exportLineRow, error) {
	q := `SELECT p.number, COALESCE(l.product_name, ''), COALESCE(l.hsn_code::text, ''),
		l.quantity, l.qty_kind, l.qty_unit, l.rate, l.pre_tax_amount, COALESCE(l.remarks, '')
		FROM finance_invoices.posted_invoices p
		JOIN finance_invoices.posted_invoice_lines l ON l.posted_invoice_id = p.id
		WHERE NOT EXISTS (SELECT 1 FROM finance_invoices.cancelled_invoices c WHERE c.posted_invoice_id = p.id)
		ORDER BY p.datetime DESC, p.id DESC, l.id`
	rows, err := pool.Query(ctx, q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []exportLineRow
	for rows.Next() {
		var number, product, hsn, remarks string
		var qty, qtyKind, qtyUnit, rate, pre string
		if err := rows.Scan(&number, &product, &hsn, &qty, &qtyKind, &qtyUnit, &rate, &pre, &remarks); err != nil {
			return nil, err
		}
		out = append(out, exportLineRow{
			InvoiceNumber: number,
			Product:       product,
			HSN:           hsn,
			Quantity:      qty,
			QtyKind:       qtyKind,
			QtyUnit:       qtyUnit,
			Rate:          rate,
			PreTax:        pre,
			Remarks:       remarks,
		})
	}
	return out, rows.Err()
}

func transactingPartyLabelCtx(app *core.App, ctx context.Context, cid int64) string {
	if fn, ok := app.GetItem[customer.TransactingPartyDisplayNameFunc]("transacting_party", "services", "display_name"); ok && fn != nil {
		if name := fn(ctx, cid); name != "" {
			return name
		}
	}
	return fmt.Sprintf("Transacting party #%d", cid)
}
