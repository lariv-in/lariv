package lib

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lariv-in/lariv/core"
	companies "github.com/lariv-in/lariv/plugins/companies/lib"
	financecommon "github.com/lariv-in/lariv/plugins/finance_common/lib"
	formula "github.com/lariv-in/lariv/plugins/lariv_formula/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
)

// pdfRoot is the context an invoice Typst template renders against. The json
// tags are the names templates use; they match the Rust `PdfRoot`, so a
// template written for the Rust app (after jinja_to_gotemplate.py) reads the
// same fields. Free text is NOT escaped here: templates pass it through the
// `typst` / `typstStr` functions where it lands in markup or a string.
type pdfRoot struct {
	ID               int64       `json:"ID"`
	Number           string      `json:"Number"`
	References       [][2]string `json:"References"`
	PaymentReference string `json:"PaymentReference"`
	BankAccount      string `json:"BankAccount"`
	Remarks          string `json:"Remarks"`

	Datetime            string `json:"Datetime"`
	DatetimeDisplay     string `json:"DatetimeDisplay"`
	DatetimeYear        int    `json:"DatetimeYear"`
	DatetimeMonth       int    `json:"DatetimeMonth"`
	DatetimeDay         int    `json:"DatetimeDay"`
	DeliveryDate        string `json:"DeliveryDate"`
	DeliveryDateDisplay string `json:"DeliveryDateDisplay"`

	CustomerID  int64                        `json:"CustomerID"`
	Customer    pdfCustomer                  `json:"Customer"`
	PaymentTerm financecommon.PDFPaymentTerm `json:"PaymentTerm"`
	Taxes       []financecommon.PDFTax       `json:"Taxes"`
	Lines       []pdfLine                    `json:"Lines"`
	Payments    []financecommon.PDFPayment   `json:"Payments"`

	CurrencySymbol string `json:"CurrencySymbol"`

	CompanyName             string `json:"company_name"`
	CompanyAddress          string `json:"company_address"`
	CompanyPhone            string `json:"company_phone"`
	CompanyGSTIN            string `json:"company_gstin"`
	PlaceOfSupply           string `json:"place_of_supply"`
	CompanyLogoVNodeID      *int64 `json:"company_logo_vnode_id"`
	CompanySignatureVNodeID *int64 `json:"company_signature_vnode_id"`

	// InvoiceType is quotation, draft, posted, "partially paid", paid or cancelled.
	InvoiceType string `json:"InvoiceType"`
}

type pdfCustomer struct {
	financecommon.PDFPartyFields
	CustomerType string `json:"CustomerType"`
}

type pdfLine struct {
	ID        int64                    `json:"ID"`
	ProductID int64                    `json:"ProductID"`
	Product   financecommon.PDFProduct `json:"Product"`
	Quantity  string                   `json:"Quantity"`
	// QtyKind and QtyUnit describe the measure Quantity is expressed in.
	QtyKind string `json:"QtyKind"`
	QtyUnit string `json:"QtyUnit"`
	Rate    string `json:"Rate"`
	Amount  string `json:"Amount"`
	Remarks string `json:"Remarks"`
	// Variables holds the values typed on the line, keyed by variable name.
	Variables map[string]any `json:"Variables"`
	// VariableLines is one "Name: value" row per typed variable.
	VariableLines []string               `json:"VariableLines"`
	Taxes         []financecommon.PDFTax `json:"Taxes"`
}

// invoiceTables names the tables behind one invoice lifecycle tab.
type invoiceTables struct {
	Title        string
	InvoiceType  string
	Header       string
	Lines        string
	LineTaxes    string
	HeaderTaxes  string
	DocColumn    string // line/tax tables' foreign key to the header
	LineColumn   string // line-tax table's foreign key to the line
	TermColumn   string // header column holding the payment term id
	NumberSQL    string
	TermTable    string
	TermIDColumn string
}

func invoiceTablesFor(tab string) invoiceTables {
	switch tab {
	case "quotations":
		return invoiceTables{
			Title: "Quotation", InvoiceType: "quotation",
			Header: "finance_invoices.quotation_invoices", Lines: "finance_invoices.quotation_invoice_lines",
			LineTaxes: "finance_invoices.quotation_invoice_line_taxes", HeaderTaxes: "finance_invoices.quotation_invoice_taxes",
			DocColumn: "quotation_invoice_id", LineColumn: "quotation_invoice_line_id", TermColumn: "quotation_payment_term_id",
			NumberSQL: "COALESCE(number, '')",
		}
	case "posted":
		return invoiceTables{
			Title: "Invoice", InvoiceType: "posted",
			Header: "finance_invoices.posted_invoices", Lines: "finance_invoices.posted_invoice_lines",
			LineTaxes: "finance_invoices.posted_invoice_line_taxes", HeaderTaxes: "finance_invoices.posted_invoice_taxes",
			DocColumn: "posted_invoice_id", LineColumn: "posted_invoice_line_id", TermColumn: "posted_payment_term_id",
			NumberSQL: "COALESCE(number, '')",
		}
	case "cancelled":
		return invoiceTables{
			Title: "Cancelled Invoice", InvoiceType: "cancelled",
			Header: "finance_invoices.cancelled_invoices", Lines: "finance_invoices.cancelled_invoice_lines",
			LineTaxes: "finance_invoices.cancelled_invoice_line_taxes", HeaderTaxes: "finance_invoices.cancelled_invoice_taxes",
			DocColumn: "cancelled_invoice_id", LineColumn: "cancelled_invoice_line_id", TermColumn: "posted_payment_term_id",
			NumberSQL: "COALESCE(number, '')",
		}
	default:
		return invoiceTables{
			Title: "Draft Invoice", InvoiceType: "draft",
			Header: "finance_invoices.draft_invoices", Lines: "finance_invoices.draft_invoice_lines",
			LineTaxes: "finance_invoices.draft_invoice_line_taxes", HeaderTaxes: "finance_invoices.draft_invoice_taxes",
			DocColumn: "draft_invoice_id", LineColumn: "draft_invoice_line_id", TermColumn: "draft_payment_term_id",
			NumberSQL: "COALESCE(number, '')",
		}
	}
}

// invoicePDF is a loaded invoice ready to render.
type invoicePDF struct {
	Root pdfRoot
	// Title names the document in the UI ("INV/…" or "#12").
	Title      string
	GrandTotal formula.Decimal
}

// loadInvoicePDF reads the invoice behind tab/id into the template context.
func loadInvoicePDF(ctx context.Context, app *core.App, pool *pgxpool.Pool, tab string, id int64) (invoicePDF, error) {
	t := invoiceTablesFor(tab)

	var number, payRef, remarks string
	var refs [][2]string
	var bankAcctID, termID *int64
	var dt time.Time
	var delivDate *time.Time
	var partyID int64
	err := pool.QueryRow(ctx, fmt.Sprintf(`SELECT %s, datetime, transacting_party_id, COALESCE("references", '[]'::jsonb),
		COALESCE(payment_reference, ''), bank_account_id, COALESCE(remarks, ''),
		delivery_date, %s FROM %s WHERE id = $1`, t.NumberSQL, t.TermColumn, t.Header), id).
		Scan(&number, &dt, &partyID, &refs, &payRef, &bankAcctID, &remarks, &delivDate, &termID)
	if err != nil {
		return invoicePDF{}, fmt.Errorf("load %s %d: %w", t.Header, id, err)
	}

	var curSym string
	minor := 2
	_ = pool.QueryRow(ctx, `
		SELECT COALESCE(c.symbol, ''), c.minor_unit
		FROM finance_accounts.accounting_preferences p
		JOIN finance_accounts.currencies c ON c.id = p.default_currency_id
		WHERE p.id = 1`).Scan(&curSym, &minor)

	loc := usersLib.Location(app, ctx)
	dtInLoc := dt.In(loc)
	root := pdfRoot{
		ID:               id,
		Number:           number,
		References:       refs,
		PaymentReference: payRef,
		Remarks:          remarks,
		Datetime:         dtInLoc.Format(time.RFC3339),
		DatetimeDisplay:  dtInLoc.Format(financecommon.PDFDateFormat),
		DatetimeYear:     dtInLoc.Year(),
		DatetimeMonth:    int(dtInLoc.Month()),
		DatetimeDay:      dtInLoc.Day(),
		CustomerID:       partyID,
		CurrencySymbol:   strings.TrimSpace(curSym),
		InvoiceType:      t.InvoiceType,
		Taxes:            []financecommon.PDFTax{},
		Lines:            []pdfLine{},
		Payments:         []financecommon.PDFPayment{},
	}
	if delivDate != nil {
		root.DeliveryDate = delivDate.Format("2006-01-02")
		root.DeliveryDateDisplay = delivDate.Format(financecommon.PDFDateFormat)
	}

	if partyID > 0 {
		fields, kind, err := financecommon.LoadPartyFields(ctx, pool, partyID)
		if err != nil {
			return invoicePDF{}, err
		}
		root.Customer = pdfCustomer{PDFPartyFields: fields, CustomerType: kind}
		root.PlaceOfSupply = companies.StateWithCode(fields.State, fields.GSTIN)
	}

	company, hasCompany := financecommon.LoadCompanyPresentation(ctx, pool, "finance_invoices.invoice_preferences")
	if hasCompany {
		root.CompanyName = company.Name
		root.CompanyAddress = company.Address
		root.CompanyPhone = company.Phone
		root.CompanyGSTIN = company.GSTIN
		root.CompanyLogoVNodeID = company.LogoVNodeID
	}
	var signatureVNodeID *int64
	if err := pool.QueryRow(ctx, `SELECT signature_vnode_id FROM finance_invoices.invoice_preferences WHERE id = 1`).Scan(&signatureVNodeID); err == nil && signatureVNodeID != nil && *signatureVNodeID > 0 {
		root.CompanySignatureVNodeID = signatureVNodeID
	}
	bankID := int64(0)
	switch {
	case bankAcctID != nil && *bankAcctID > 0:
		bankID = *bankAcctID
	case hasCompany:
		bankID = company.BankAccount
	}
	if bankID > 0 {
		label := financecommon.BankAccountLabel(ctx, pool, bankID)
		var ifsc string
		if err := pool.QueryRow(ctx, `SELECT COALESCE(ifsc_code, '') FROM bank_accounts.bank_accounts WHERE id = $1`, bankID).Scan(&ifsc); err == nil && strings.TrimSpace(ifsc) != "" {
			if label != "" {
				label += "\nIFSC: " + strings.TrimSpace(ifsc)
			} else {
				label = "IFSC: " + strings.TrimSpace(ifsc)
			}
		}
		root.BankAccount = financecommon.TypstAddressLines(label)
	}

	lines, subtotal, err := loadInvoicePDFLines(ctx, pool, t, id, minor)
	if err != nil {
		return invoicePDF{}, err
	}
	root.Lines = lines
	root.Taxes, err = financecommon.LoadHeaderTaxes(ctx, pool, t.HeaderTaxes, t.DocColumn, id)
	if err != nil {
		return invoicePDF{}, err
	}

	termTable, termColumn := invoicePaymentTermTable(tab)
	root.PaymentTerm = financecommon.LoadPaymentTerm(ctx, pool, financecommon.PaymentTermQuery{
		Table: termTable, Column: termColumn, TermID: termID, Anchor: dt,
		Symbol: root.CurrencySymbol, MinorUnit: minor, Concrete: tab == "posted" || tab == "cancelled",
	})
	applyInvoiceSettlement(ctx, pool, tab, id, minor, &root)

	grand := subtotal
	for _, ln := range root.Lines {
		pre, _ := formula.ParseDecimal(ln.Amount)
		for _, tx := range ln.Taxes {
			pct, _ := formula.ParseDecimal(tx.Percentage)
			grand = grand.Add(financecommon.TaxAmount(pre, pct, tx.TaxType))
		}
	}
	for _, tx := range root.Taxes {
		pct, _ := formula.ParseDecimal(tx.Percentage)
		grand = grand.Add(financecommon.TaxAmount(subtotal, pct, tx.TaxType))
	}

	title := number
	if title == "" {
		title = fmt.Sprintf("#%d", id)
	}
	return invoicePDF{Root: root, Title: title, GrandTotal: grand}, nil
}

func loadInvoicePDFLines(ctx context.Context, pool *pgxpool.Pool, t invoiceTables, id int64, minor int) ([]pdfLine, formula.Decimal, error) {
	rows, err := pool.Query(ctx, fmt.Sprintf(`
		SELECT l.id, COALESCE(l.product_id, 0), l.product_name, COALESCE(l.product_remarks, ''), COALESCE(l.hsn_code, 0),
		       COALESCE(l.variable_types, '{}'), COALESCE(l.sales_price_formula, ''),
		       l.quantity, l.qty_kind, l.qty_unit, l.rate, l.pre_tax_amount, COALESCE(l.remarks, ''),
		       COALESCE(l.variable_values, '{}'), COALESCE(p.product_kind::text, 'Goods')
		FROM %s l
		LEFT JOIN finance_products.products p ON p.id = l.product_id
		WHERE l.%s = $1 ORDER BY l.id`, t.Lines, t.DocColumn), id)
	if err != nil {
		return nil, formula.Zero, err
	}
	defer rows.Close()
	lines := []pdfLine{}
	lineIDs := []int64{}
	subtotal := formula.Zero
	for rows.Next() {
		var ln pdfLine
		var name, productRemarks, types, salesFormula, variables, kind string
		var hsn int64
		var qty, rate, pre formula.Decimal
		if err := rows.Scan(&ln.ID, &ln.ProductID, &name, &productRemarks, &hsn, &types, &salesFormula,
			&qty, &ln.QtyKind, &ln.QtyUnit, &rate, &pre, &ln.Remarks, &variables, &kind); err != nil {
			return nil, formula.Zero, err
		}
		subtotal = subtotal.Add(pre)
		ln.Product = financecommon.PDFProduct{
			ID: ln.ProductID, Name: name, ProductType: kind, HSNCode: hsn, Remarks: productRemarks,
			VariableTypes: financecommon.ParseJSONObject(types), SalesPriceFormula: salesFormula,
		}
		ln.Quantity = qty.String()
		ln.Rate = rate.String()
		ln.Amount = pre.FormatFixed(minor)
		ln.Variables = financecommon.ParseJSONObject(variables)
		ln.VariableLines = financecommon.FormatVariableLines(variables)
		if ln.VariableLines == nil {
			ln.VariableLines = []string{}
		}
		ln.Taxes = []financecommon.PDFTax{}
		lineIDs = append(lineIDs, ln.ID)
		lines = append(lines, ln)
	}
	if err := rows.Err(); err != nil {
		return nil, formula.Zero, err
	}
	rows.Close()

	taxes, err := financecommon.LoadLineTaxes(ctx, pool, t.LineTaxes, t.LineColumn, lineIDs)
	if err != nil {
		return nil, formula.Zero, err
	}
	for i := range lines {
		if got := taxes[lines[i].ID]; got != nil {
			lines[i].Taxes = got
		}
	}
	return lines, subtotal, nil
}

// applyInvoiceSettlement fills InvoiceType and Payments for a posted (or
// cancelled) invoice from posted_invoices.status and invoice_paid_amounts
// (falling back to legacy partially_paid_invoices; paid_invoices is deprecated).
func applyInvoiceSettlement(ctx context.Context, pool *pgxpool.Pool, tab string, docID int64, minor int, root *pdfRoot) {
	settleID := invoiceSettlementID(ctx, pool, tab, docID)
	if settleID <= 0 {
		return
	}
	var docStatus string
	_ = pool.QueryRow(ctx, `SELECT status::text FROM finance_invoices.posted_invoices WHERE id = $1`, settleID).Scan(&docStatus)
	paidAmounts, _, ipaErr := loadInvoicePaidAmounts(ctx, pool, settleID)
	hasIPA := ipaErr == nil && len(paidAmounts) > 0
	if tab == "posted" {
		if docStatus == StatusPaid {
			root.InvoiceType = "paid"
		} else if docStatus == StatusPartiallyPaid || hasIPA {
			root.InvoiceType = "partially paid"
		} else {
			var partial bool
			if pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM finance_invoices.partially_paid_invoices WHERE posted_invoice_id = $1)`, settleID).Scan(&partial) == nil && partial {
				root.InvoiceType = "partially paid"
			}
		}
	}
	if hasIPA {
		for _, rec := range paidAmounts {
			pay := financecommon.PDFPayment{
				ID:     rec.PaymentID,
				Amount: rec.Amount.FormatFixed(minor),
			}
			whenInLoc := rec.CreatedAt.In(usersLib.LocationFromContext(ctx))
			pay.Datetime = whenInLoc.Format(time.RFC3339)
			pay.DatetimeDisplay = whenInLoc.Format(financecommon.PDFDateFormat)
			root.Payments = append(root.Payments, pay)
		}
		return
	}
	rows, err := pool.Query(ctx, `
		SELECT p.id, p.amount, p.datetime
		FROM finance_invoices.partially_paid_invoices pp
		JOIN finance_payments.payments p ON p.id = pp.payment_id
		WHERE pp.posted_invoice_id = $1
		ORDER BY p.datetime`, settleID)
	if err != nil {
		return
	}
	defer rows.Close()
	for rows.Next() {
		var pay financecommon.PDFPayment
		var amt formula.Decimal
		var when time.Time
		if rows.Scan(&pay.ID, &amt, &when) != nil {
			continue
		}
		pay.Amount = amt.FormatFixed(minor)
		whenInLoc := when.In(usersLib.LocationFromContext(ctx))
		pay.Datetime = whenInLoc.Format(time.RFC3339)
		pay.DatetimeDisplay = whenInLoc.Format(financecommon.PDFDateFormat)
		root.Payments = append(root.Payments, pay)
	}
}

func invoicePaymentTermTable(tab string) (table, column string) {
	switch tab {
	case "quotations":
		return "finance_invoices.quotation_payment_term_lines", "quotation_payment_term_id"
	case "posted", "cancelled":
		return "finance_invoices.posted_payment_term_lines", "posted_payment_term_id"
	default:
		return "finance_invoices.draft_payment_term_lines", "draft_payment_term_id"
	}
}

func invoiceSettlementID(ctx context.Context, pool *pgxpool.Pool, tab string, docID int64) int64 {
	switch tab {
	case "posted":
		return docID
	case "cancelled":
		var postedID int64
		if pool.QueryRow(ctx, `SELECT posted_invoice_id FROM finance_invoices.cancelled_invoices WHERE id = $1`, docID).Scan(&postedID) != nil {
			return 0
		}
		return postedID
	default:
		return 0
	}
}
