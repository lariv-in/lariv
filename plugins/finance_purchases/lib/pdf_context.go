package lib

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	companies "github.com/lariv-in/lariv/plugins/companies/lib"
	financecommon "github.com/lariv-in/lariv/plugins/finance_common/lib"
	formula "github.com/lariv-in/lariv/plugins/lariv_formula/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
)

// pdfRoot is the context a purchase Typst template renders against. The json
// tags are the names templates use; they match the Rust purchase `PdfRoot`.
// Free text is not escaped here: templates pass it through `typst` / `typstStr`.
type pdfRoot struct {
	ID               int64       `json:"ID"`
	InternalNumber   string      `json:"InternalNumber"`
	Number           string      `json:"Number"`
	References       [][2]string `json:"References"`
	PaymentReference string      `json:"PaymentReference"`
	BankAccount      string `json:"BankAccount"`
	Remarks          string `json:"Remarks"`

	Datetime            string `json:"Datetime"`
	DatetimeDisplay     string `json:"DatetimeDisplay"`
	DatetimeYear        int    `json:"DatetimeYear"`
	DatetimeMonth       int    `json:"DatetimeMonth"`
	DatetimeDay         int    `json:"DatetimeDay"`
	DeliveryDate        string `json:"DeliveryDate"`
	DeliveryDateDisplay string `json:"DeliveryDateDisplay"`

	VendorID    int64                        `json:"VendorID"`
	Vendor      pdfVendor                    `json:"Vendor"`
	PaymentTerm financecommon.PDFPaymentTerm `json:"PaymentTerm"`
	Taxes       []financecommon.PDFTax       `json:"Taxes"`
	Lines       []pdfLine                    `json:"Lines"`
	// Payments is always empty: purchases record no payments in this build.
	Payments []financecommon.PDFPayment `json:"Payments"`

	CurrencySymbol string `json:"CurrencySymbol"`

	CompanyName             string `json:"company_name"`
	CompanyAddress          string `json:"company_address"`
	CompanyPhone            string `json:"company_phone"`
	CompanyGSTIN            string `json:"company_gstin"`
	PlaceOfSupply           string `json:"place_of_supply"`
	CompanyLogoVNodeID      *int64 `json:"company_logo_vnode_id"`
	CompanySignatureVNodeID *int64 `json:"company_signature_vnode_id"`

	// PurchaseType is draft, posted or cancelled.
	PurchaseType string `json:"PurchaseType"`
}

type pdfVendor struct {
	financecommon.PDFPartyFields
	VendorType string `json:"VendorType"`
}

type pdfLine struct {
	ID            int64                    `json:"ID"`
	ProductID     int64                    `json:"ProductID"`
	Product       financecommon.PDFProduct `json:"Product"`
	Quantity      string                   `json:"Quantity"`
	Rate          string                   `json:"Rate"`
	Amount        string                   `json:"Amount"`
	Remarks       string                   `json:"Remarks"`
	Variables     map[string]any           `json:"Variables"`
	VariableLines []string                 `json:"VariableLines"`
	Taxes         []financecommon.PDFTax   `json:"Taxes"`
}

type purchaseTables struct {
	Title       string
	Type        string
	Header      string
	Lines       string
	LineTaxes   string
	HeaderTaxes string
	DocColumn   string
	LineColumn  string
	TermColumn  string
	TermTable   string
	Concrete    bool
}

func purchaseTablesFor(tab string) purchaseTables {
	switch tab {
	case "posted":
		return purchaseTables{
			Title: "Purchase", Type: "posted",
			Header: "finance_purchases.posted_purchases", Lines: "finance_purchases.posted_purchase_lines",
			LineTaxes: "finance_purchases.posted_purchase_line_taxes", HeaderTaxes: "finance_purchases.posted_purchase_taxes",
			DocColumn: "posted_purchase_id", LineColumn: "posted_purchase_line_id", TermColumn: "posted_payment_term_id",
			TermTable: "finance_purchases.posted_purchase_payment_term_lines", Concrete: true,
		}
	case "cancelled":
		return purchaseTables{
			Title: "Cancelled Purchase", Type: "cancelled",
			Header: "finance_purchases.cancelled_purchases", Lines: "finance_purchases.cancelled_purchase_lines",
			LineTaxes: "finance_purchases.cancelled_purchase_line_taxes", HeaderTaxes: "finance_purchases.cancelled_purchase_taxes",
			DocColumn: "cancelled_purchase_id", LineColumn: "cancelled_purchase_line_id", TermColumn: "posted_payment_term_id",
			TermTable: "finance_purchases.posted_purchase_payment_term_lines", Concrete: true,
		}
	default:
		return purchaseTables{
			Title: "Draft Purchase", Type: "draft",
			Header: "finance_purchases.draft_purchases", Lines: "finance_purchases.draft_purchase_lines",
			LineTaxes: "finance_purchases.draft_purchase_line_taxes", HeaderTaxes: "finance_purchases.draft_purchase_taxes",
			DocColumn: "draft_purchase_id", LineColumn: "draft_purchase_line_id", TermColumn: "draft_payment_term_id",
			TermTable: "finance_purchases.draft_purchase_payment_term_lines",
		}
	}
}

// purchasePDF is a loaded purchase ready to render.
type purchasePDF struct {
	Root       pdfRoot
	Title      string
	GrandTotal formula.Decimal
}

func loadPurchasePDF(ctx context.Context, pool *pgxpool.Pool, tab string, id int64) (purchasePDF, error) {
	t := purchaseTablesFor(tab)

	var internalNumber, number, payRef, remarks string
	var refs [][2]string
	var bankAcctID, termID *int64
	var dt time.Time
	var delivDate *time.Time
	var partyID int64
	err := pool.QueryRow(ctx, fmt.Sprintf(`SELECT internal_number, COALESCE(number, ''), datetime, delivery_date, transacting_party_id,
		COALESCE("references", '[]'::jsonb), COALESCE(payment_reference, ''), bank_account_id, COALESCE(remarks, ''), %s
		FROM %s WHERE id = $1`, t.TermColumn, t.Header), id).
		Scan(&internalNumber, &number, &dt, &delivDate, &partyID, &refs, &payRef, &bankAcctID, &remarks, &termID)
	if err != nil {
		return purchasePDF{}, fmt.Errorf("load %s %d: %w", t.Header, id, err)
	}

	var curSym string
	minor := 2
	_ = pool.QueryRow(ctx, `
		SELECT COALESCE(c.symbol, ''), c.minor_unit
		FROM finance_accounts.accounting_preferences p
		JOIN finance_accounts.currencies c ON c.id = p.default_currency_id
		WHERE p.id = 1`).Scan(&curSym, &minor)

	dtInLoc := dt.In(usersLib.LocationFromContext(ctx))
	root := pdfRoot{
		ID:               id,
		InternalNumber:   internalNumber,
		Number:           number,
		References:       refs,
		PaymentReference: payRef,
		Remarks:          remarks,
		Datetime:         dtInLoc.Format(time.RFC3339),
		DatetimeDisplay:  dtInLoc.Format(financecommon.PDFDateFormat),
		DatetimeYear:     dtInLoc.Year(),
		DatetimeMonth:    int(dtInLoc.Month()),
		DatetimeDay:      dtInLoc.Day(),
		VendorID:         partyID,
		CurrencySymbol:   strings.TrimSpace(curSym),
		PurchaseType:     t.Type,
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
			return purchasePDF{}, err
		}
		root.Vendor = pdfVendor{PDFPartyFields: fields, VendorType: kind}
		root.PlaceOfSupply = companies.StateWithCode(fields.State, fields.GSTIN)
	}

	// Purchase preferences hold the issuing company as plain text columns.
	var coName, coAddr, coPhone string
	var defaultBank, signatureVNodeID *int64
	if pool.QueryRow(ctx, `SELECT COALESCE(company_name, ''), COALESCE(company_address, ''), COALESCE(company_phone, ''), default_bank_account_id, signature_vnode_id
		FROM finance_purchases.purchase_preferences WHERE id = 1`).Scan(&coName, &coAddr, &coPhone, &defaultBank, &signatureVNodeID) == nil {
		root.CompanyName = strings.Join(strings.Fields(coName), " ")
		root.CompanyAddress = financecommon.TypstAddressLines(financecommon.TypstMarkup(strings.TrimSpace(coAddr)))
		root.CompanyPhone = strings.TrimSpace(coPhone)
		if signatureVNodeID != nil && *signatureVNodeID > 0 {
			root.CompanySignatureVNodeID = signatureVNodeID
		}
	}
	bankID := int64(0)
	switch {
	case bankAcctID != nil && *bankAcctID > 0:
		bankID = *bankAcctID
	case defaultBank != nil && *defaultBank > 0:
		bankID = *defaultBank
	}
	if bankID > 0 {
		root.BankAccount = financecommon.TypstAddressLines(financecommon.BankAccountLabel(ctx, pool, bankID))
	}

	lines, subtotal, err := loadPurchasePDFLines(ctx, pool, t, id, minor)
	if err != nil {
		return purchasePDF{}, err
	}
	root.Lines = lines
	root.Taxes, err = financecommon.LoadHeaderTaxes(ctx, pool, t.HeaderTaxes, t.DocColumn, id)
	if err != nil {
		return purchasePDF{}, err
	}
	root.PaymentTerm = financecommon.LoadPaymentTerm(ctx, pool, financecommon.PaymentTermQuery{
		Table: t.TermTable, Column: t.TermColumn, TermID: termID, Anchor: dt,
		Symbol: root.CurrencySymbol, MinorUnit: minor, Concrete: t.Concrete,
	})

	grand := subtotal.Add(documentTaxTotal(subtotal, root.Lines, root.Taxes))
	title := internalNumber
	if title == "" {
		title = number
	}
	if title == "" {
		title = fmt.Sprintf("#%d", id)
	}
	return purchasePDF{Root: root, Title: title, GrandTotal: grand}, nil
}

func loadPurchasePDFLines(ctx context.Context, pool *pgxpool.Pool, t purchaseTables, id int64, minor int) ([]pdfLine, formula.Decimal, error) {
	rows, err := pool.Query(ctx, fmt.Sprintf(`
		SELECT l.id, COALESCE(l.product_id, 0), l.product_name, COALESCE(p.remarks, ''), COALESCE(l.hsn_code, 0),
		       COALESCE(p.variables, '{}'), COALESCE(p.sales_price_formula, ''), COALESCE(p.product_kind::text, 'Goods'),
		       l.quantity, l.rate, l.pre_tax_amount, COALESCE(l.remarks, ''), COALESCE(l.variable_values, '{}')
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
		var name, productRemarks, types, salesFormula, kind, variables string
		var hsn int64
		var qty, rate, pre formula.Decimal
		if err := rows.Scan(&ln.ID, &ln.ProductID, &name, &productRemarks, &hsn, &types, &salesFormula, &kind,
			&qty, &rate, &pre, &ln.Remarks, &variables); err != nil {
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

// documentTaxTotal follows the default template: line taxes when every header
// tax also appears on a line, otherwise the header taxes on the untaxed total.
func documentTaxTotal(sub formula.Decimal, lines []pdfLine, header []financecommon.PDFTax) formula.Decimal {
	lineNames := map[string]struct{}{}
	for _, ln := range lines {
		for _, t := range ln.Taxes {
			lineNames[t.Name] = struct{}{}
		}
	}
	headerOnly := false
	for _, t := range header {
		if _, ok := lineNames[t.Name]; !ok {
			headerOnly = true
			break
		}
	}
	total := formula.Zero
	if len(lineNames) > 0 && !headerOnly {
		for _, ln := range lines {
			pre, _ := formula.ParseDecimal(ln.Amount)
			for _, t := range ln.Taxes {
				pct, _ := formula.ParseDecimal(t.Percentage)
				total = total.Add(financecommon.TaxAmount(pre, pct, t.TaxType))
			}
		}
		return total
	}
	for _, t := range header {
		pct, _ := formula.ParseDecimal(t.Percentage)
		total = total.Add(financecommon.TaxAmount(sub, pct, t.TaxType))
	}
	return total
}
