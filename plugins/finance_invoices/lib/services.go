package lib

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lariv-in/lariv/core"
	financeaccounts "github.com/lariv-in/lariv/plugins/finance_accounts/lib"
	financecommon "github.com/lariv-in/lariv/plugins/finance_common/lib"
	financecreditnotes "github.com/lariv-in/lariv/plugins/finance_creditnotes/lib"
	financepayments "github.com/lariv-in/lariv/plugins/finance_payments/lib"
	financeproducts "github.com/lariv-in/lariv/plugins/finance_products/lib"
	financetaxes "github.com/lariv-in/lariv/plugins/finance_taxes/lib"
	financeparties "github.com/lariv-in/lariv/plugins/finance_transacting_parties/lib"
	formula "github.com/lariv-in/lariv/plugins/lariv_formula/lib"
	pgdb "github.com/lariv-in/lariv/plugins/pgdb/lib"
)

func installServices(app *core.App) {
	installLoadInvoiceRows(app)
	app.SetItem(CreateDraftInvoiceFunc(func(ctx context.Context, in InvoiceInput) (int64, error) {
		pool, err := poolFromBus(app)
		if err != nil {
			return 0, err
		}
		return createInvoiceDoc(ctx, app, pool, "draft", in)
	}), busNamespace, "services", "create_draft")

	app.SetItem(UpdateDraftInvoiceFunc(func(ctx context.Context, id int64, in InvoiceInput) error {
		pool, err := poolFromBus(app)
		if err != nil {
			return err
		}
		return updateInvoiceDoc(ctx, app, pool, "draft", id, in)
	}), busNamespace, "services", "update_draft")

	app.SetItem(DeleteDraftInvoiceFunc(func(ctx context.Context, id int64) error {
		pool, err := poolFromBus(app)
		if err != nil {
			return err
		}
		return deleteDraftInvoice(ctx, pool, id)
	}), busNamespace, "services", "delete_draft")

	app.SetItem(PostDraftInvoiceFunc(func(ctx context.Context, id int64) (int64, error) {
		pool, err := poolFromBus(app)
		if err != nil {
			return 0, err
		}
		return postDraftInvoice(ctx, app, pool, id)
	}), busNamespace, "services", "post_draft")

	app.SetItem(ResetPostedInvoiceFunc(func(ctx context.Context, postedID int64) (int64, error) {
		pool, err := poolFromBus(app)
		if err != nil {
			return 0, err
		}
		return resetPostedToDraft(ctx, app, pool, postedID)
	}), busNamespace, "services", "reset_posted_to_draft")

	app.SetItem(CreateQuotationFunc(func(ctx context.Context, in InvoiceInput) (int64, error) {
		pool, err := poolFromBus(app)
		if err != nil {
			return 0, err
		}
		return createInvoiceDoc(ctx, app, pool, "quotation", in)
	}), busNamespace, "services", "create_quotation")

	app.SetItem(UpdateQuotationFunc(func(ctx context.Context, id int64, in InvoiceInput) error {
		pool, err := poolFromBus(app)
		if err != nil {
			return err
		}
		return updateInvoiceDoc(ctx, app, pool, "quotation", id, in)
	}), busNamespace, "services", "update_quotation")

	app.SetItem(DeleteQuotationFunc(func(ctx context.Context, id int64) error {
		pool, err := poolFromBus(app)
		if err != nil {
			return err
		}
		tag, err := pool.Exec(ctx, `DELETE FROM finance_invoices.quotation_invoices WHERE id = $1`, id)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return pgx.ErrNoRows
		}
		return nil
	}), busNamespace, "services", "delete_quotation")

	app.SetItem(SearchInvoicesFunc(func(ctx context.Context, tab, query string, limit int) ([]InvoiceSummary, error) {
		pool, err := poolFromBus(app)
		if err != nil {
			return nil, err
		}
		return searchInvoices(ctx, pool, tab, query, limit)
	}), busNamespace, "services", "search_invoices")

	app.SetItem(financeparties.StatementEntriesFunc(func(ctx context.Context, customerID int64) ([]financeparties.StatementEntry, error) {
		pool, err := poolFromBus(app)
		if err != nil {
			return nil, err
		}
		totalExpr := financecommon.GrandTotalSQLExpr("p",
			"finance_invoices.posted_invoice_lines", "posted_invoice_id",
			"finance_invoices.posted_invoice_line_taxes", "posted_invoice_line_id",
			"finance_invoices.posted_invoice_taxes", "posted_invoice_id")
		rows, err := pool.Query(ctx, fmt.Sprintf(`
			SELECT p.datetime, p.number, COALESCE(p.remarks, ''), %s
			FROM finance_invoices.posted_invoices p
			LEFT JOIN finance_invoices.posted_invoice_lines l ON l.posted_invoice_id = p.id
			WHERE p.transacting_party_id = $1
			  AND NOT EXISTS (SELECT 1 FROM finance_invoices.cancelled_invoices c WHERE c.posted_invoice_id = p.id)
			GROUP BY p.id ORDER BY p.datetime ASC, p.id ASC`, totalExpr), customerID)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		var out []financeparties.StatementEntry
		for rows.Next() {
			var e financeparties.StatementEntry
			if err := rows.Scan(&e.Date, &e.Number, &e.Remarks, &e.Amount); err != nil {
				return nil, err
			}
			e.Kind = financeparties.StatementInvoice
			out = append(out, e)
		}
		return out, rows.Err()
	}), busNamespace, "services", "statement_entries")
}

// docTxHook runs inside a create or update transaction, after the document and its lines are
// written and before the commit. An error rolls the whole write back.
type docTxHook func(ctx context.Context, tx pgx.Tx, id int64) error

func createInvoiceDoc(ctx context.Context, app *core.App, pool *pgxpool.Pool, kind string, in InvoiceInput) (int64, error) {
	return createInvoiceDocTx(ctx, app, pool, kind, in, nil)
}

// createInvoiceDocTx is createInvoiceDoc that calls after, when not nil, in the same transaction.
func createInvoiceDocTx(ctx context.Context, app *core.App, pool *pgxpool.Pool, kind string, in InvoiceInput, after docTxHook) (int64, error) {
	if in.TransactingPartyID <= 0 {
		return 0, errors.New("transacting party is required")
	}
	if len(in.Lines) == 0 {
		return 0, errors.New("at least one line is required")
	}
	getProd, _ := app.GetItem[financeproducts.GetProductFunc]("finance_products", "services", "get_product")
	priceFn, _ := app.GetItem[financeproducts.PriceLineFunc]("finance_products", "services", "price_line")

	tx, err := pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	hdrTable := "finance_invoices.draft_invoices"
	num := strings.TrimSpace(in.Number)
	if kind == "quotation" {
		hdrTable = "finance_invoices.quotation_invoices"
		if num == "" {
			var fmtStr string
			_ = tx.QueryRow(ctx, `SELECT COALESCE(NULLIF(quotation_number_format, ''), $1) FROM finance_invoices.invoice_preferences WHERE id = 1`, defaultQuotationNumFmt).Scan(&fmtStr)
			if fmtStr == "" {
				fmtStr = defaultQuotationNumFmt
			}
			var seq int64
			if err := tx.QueryRow(ctx, `SELECT nextval('finance_invoices.quotation_number_seq')`).Scan(&seq); err != nil {
				return 0, err
			}
			num, err = financecommon.RenderNumberTemplate(fmtStr, financecommon.NewNumberTemplateData(seq, in.Datetime, "QT"))
			if err != nil {
				return 0, err
			}
		}
	}
	var id int64
	err = tx.QueryRow(ctx, fmt.Sprintf(`
		INSERT INTO %s (
			created_at, updated_at, number, reference, eway_bill_number, payment_reference, bank_account_id, remarks, datetime, delivery_date, transacting_party_id
		) VALUES (now(), now(), NULLIF($1, ''), NULLIF($2, ''), NULLIF($3, ''), NULLIF($4, ''), $5, NULLIF($6, ''), $7, $8, $9)
		RETURNING id`, hdrTable),
		num, strings.TrimSpace(in.Reference), strings.TrimSpace(in.EwayBillNumber),
		strings.TrimSpace(in.PaymentReference), in.BankAccountID, strings.TrimSpace(in.Remarks),
		in.Datetime, in.DeliveryDate, in.TransactingPartyID,
	).Scan(&id)
	if err != nil {
		return 0, err
	}
	if err := insertInvoiceDocLines(ctx, tx, kind, id, in, getProd, priceFn); err != nil {
		return 0, err
	}
	if after != nil {
		if err := after(ctx, tx, id); err != nil {
			return 0, err
		}
	}
	return id, tx.Commit(ctx)
}

func updateInvoiceDoc(ctx context.Context, app *core.App, pool *pgxpool.Pool, kind string, id int64, in InvoiceInput) error {
	return updateInvoiceDocTx(ctx, app, pool, kind, id, in, nil)
}

// updateInvoiceDocTx is updateInvoiceDoc that calls after, when not nil, in the same transaction.
func updateInvoiceDocTx(ctx context.Context, app *core.App, pool *pgxpool.Pool, kind string, id int64, in InvoiceInput, after docTxHook) error {
	if in.TransactingPartyID <= 0 {
		return errors.New("transacting party is required")
	}
	if len(in.Lines) == 0 {
		return errors.New("at least one line is required")
	}
	getProd, _ := app.GetItem[financeproducts.GetProductFunc]("finance_products", "services", "get_product")
	priceFn, _ := app.GetItem[financeproducts.PriceLineFunc]("finance_products", "services", "price_line")

	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	hdrTable := "finance_invoices.draft_invoices"
	taxTable := "finance_invoices.draft_invoice_taxes"
	lineTable := "finance_invoices.draft_invoice_lines"
	fkCol := "draft_invoice_id"
	if kind == "quotation" {
		hdrTable = "finance_invoices.quotation_invoices"
		taxTable = "finance_invoices.quotation_invoice_taxes"
		lineTable = "finance_invoices.quotation_invoice_lines"
		fkCol = "quotation_invoice_id"
	}
	tag, err := tx.Exec(ctx, fmt.Sprintf(`
		UPDATE %s SET updated_at = now(), number = NULLIF($1, ''), reference = NULLIF($2, ''), eway_bill_number = NULLIF($3, ''),
		payment_reference = NULLIF($4, ''), bank_account_id = $5, remarks = NULLIF($6, ''), datetime = $7, delivery_date = $8, transacting_party_id = $9
		WHERE id = $10`, hdrTable),
		strings.TrimSpace(in.Number), strings.TrimSpace(in.Reference), strings.TrimSpace(in.EwayBillNumber),
		strings.TrimSpace(in.PaymentReference), in.BankAccountID, strings.TrimSpace(in.Remarks),
		in.Datetime, in.DeliveryDate, in.TransactingPartyID, id,
	)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return pgx.ErrNoRows
	}
	if _, err := tx.Exec(ctx, fmt.Sprintf(`DELETE FROM %s WHERE %s = $1`, taxTable, fkCol), id); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, fmt.Sprintf(`DELETE FROM %s WHERE %s = $1`, lineTable, fkCol), id); err != nil {
		return err
	}
	if err := insertInvoiceDocLines(ctx, tx, kind, id, in, getProd, priceFn); err != nil {
		return err
	}
	if after != nil {
		if err := after(ctx, tx, id); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

func insertInvoiceDocLines(ctx context.Context, tx pgx.Tx, kind string, docID int64, in InvoiceInput, getProd financeproducts.GetProductFunc, priceFn financeproducts.PriceLineFunc) error {
	taxTable, lineTable, lineTaxTable, fkCol, lfkCol :=
		"finance_invoices.draft_invoice_taxes", "finance_invoices.draft_invoice_lines", "finance_invoices.draft_invoice_line_taxes", "draft_invoice_id", "draft_invoice_line_id"
	if kind == "quotation" {
		taxTable, lineTable, lineTaxTable, fkCol, lfkCol =
			"finance_invoices.quotation_invoice_taxes", "finance_invoices.quotation_invoice_lines", "finance_invoices.quotation_invoice_line_taxes", "quotation_invoice_id", "quotation_invoice_line_id"
	}
	for _, tid := range in.TaxIDs {
		if _, err := tx.Exec(ctx, fmt.Sprintf(`INSERT INTO %s (%s, tax_id) VALUES ($1, $2) ON CONFLICT DO NOTHING`, taxTable, fkCol), docID, tid); err != nil {
			return err
		}
	}
	for _, l := range in.Lines {
		// A line either references a product, or stands alone with a name typed by the user.
		var productID *int64
		prodName := strings.TrimSpace(l.ProductName)
		if l.ProductID > 0 {
			id := l.ProductID
			productID = &id
		}
		if productID == nil && prodName == "" {
			return errors.New("line needs a product or a product name")
		}
		if l.Quantity.Sign() <= 0 {
			return errors.New("line quantity must be positive")
		}
		if l.Rate.Sign() < 0 {
			return errors.New("line rate must be non-negative")
		}
		qtyKind, qtyUnit, err := normalizeQtyMeasure(l.QtyKind, l.QtyUnit)
		if err != nil {
			return err
		}
		hsn := l.HSNCode
		if hsn != nil && *hsn <= 0 {
			return errors.New("line HSN/SAC code must be a positive integer")
		}
		var prodRem *string
		var varTypes, spFormula = "{}", ""
		if productID != nil {
			if getProd != nil {
				p, err := getProd(ctx, *productID)
				if err != nil {
					return err
				}
				if prodName == "" {
					prodName = p.Name
				}
				prodRem = p.Remarks
				varTypes = p.Variables
				spFormula = p.SalesPriceFormula
			} else if prodName == "" {
				prodName = fmt.Sprintf("Product #%d", *productID)
			}
		}
		vars := strings.TrimSpace(l.VariableValues)
		if vars == "" {
			vars = "{}"
		}
		unitRate := l.Rate
		preTax := l.Quantity.Mul(l.Rate)
		if productID != nil && priceFn != nil {
			u, p, err := priceFn(ctx, *productID, l.Quantity, l.Rate, vars)
			if err != nil {
				return err
			}
			unitRate = u
			preTax = p
		}
		var lineID int64
		if err := tx.QueryRow(ctx, fmt.Sprintf(`
			INSERT INTO %s (
				created_at, updated_at, %s, product_id, product_name, product_remarks, hsn_code,
				variable_types, sales_price_formula, rate, quantity, qty_kind, qty_unit, variable_values, pre_tax_amount, remarks
			) VALUES (now(), now(), $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, NULLIF($14, '')) RETURNING id`, lineTable, fkCol),
			docID, productID, prodName, prodRem, hsn, varTypes, spFormula,
			unitRate.NumericValue(), l.Quantity.NumericValue(), qtyKind, qtyUnit, vars, preTax.NumericValue(), strings.TrimSpace(l.Remarks),
		).Scan(&lineID); err != nil {
			return err
		}
		for _, tid := range l.TaxIDs {
			if _, err := tx.Exec(ctx, fmt.Sprintf(`INSERT INTO %s (%s, tax_id) VALUES ($1, $2) ON CONFLICT DO NOTHING`, lineTaxTable, lfkCol), lineID, tid); err != nil {
				return err
			}
		}
	}
	return nil
}

func deleteDraftInvoice(ctx context.Context, pool *pgxpool.Pool, id int64) error {
	tag, err := pool.Exec(ctx, `DELETE FROM finance_invoices.draft_invoices WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return pgx.ErrNoRows
	}
	return nil
}

func deleteQuotationInvoice(ctx context.Context, pool *pgxpool.Pool, id int64) error {
	tag, err := pool.Exec(ctx, `DELETE FROM finance_invoices.quotation_invoices WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return pgx.ErrNoRows
	}
	return nil
}

func createDraftFromQuotation(ctx context.Context, app *core.App, pool *pgxpool.Pool, quotationID int64) (int64, error) {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var dt time.Time
	var delDate *time.Time
	var custID int64
	var num, ref, eway, payRef, remarks string
	var bankAcctID *int64
	err = tx.QueryRow(ctx, `
		SELECT COALESCE(number, ''), COALESCE(reference, ''), COALESCE(eway_bill_number, ''), COALESCE(payment_reference, ''),
		       bank_account_id, COALESCE(remarks, ''), datetime, delivery_date, transacting_party_id
		FROM finance_invoices.quotation_invoices WHERE id = $1`, quotationID).
		Scan(&num, &ref, &eway, &payRef, &bankAcctID, &remarks, &dt, &delDate, &custID)
	if err != nil {
		return 0, err
	}
	if ref == "" {
		ref = num
	}
	var draftID int64
	if err := tx.QueryRow(ctx, `
		INSERT INTO finance_invoices.draft_invoices (
			created_at, updated_at, number, reference, eway_bill_number, payment_reference, bank_account_id, remarks, datetime, delivery_date, transacting_party_id
		) VALUES (now(), now(), NULL, NULLIF($1, ''), NULLIF($2, ''), NULLIF($3, ''), $4, NULLIF($5, ''), $6, $7, $8)
		RETURNING id`, ref, eway, payRef, bankAcctID, remarks, dt, delDate, custID).Scan(&draftID); err != nil {
		return 0, err
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO finance_invoices.draft_invoice_lines (
			created_at, updated_at, draft_invoice_id, product_id, product_name, product_remarks, hsn_code,
			variable_types, sales_price_formula, rate, quantity, qty_kind, qty_unit, variable_values, pre_tax_amount, remarks
		)
		SELECT now(), now(), $1, product_id, product_name, product_remarks, hsn_code,
		       variable_types, sales_price_formula, rate, quantity, qty_kind, qty_unit, variable_values, pre_tax_amount, remarks
		FROM finance_invoices.quotation_invoice_lines WHERE quotation_invoice_id = $2`, draftID, quotationID); err != nil {
		return 0, err
	}
	if err := runTransitionHooks(ctx, app, tx, KindQuotation, quotationID, KindDraft, draftID); err != nil {
		return 0, err
	}
	return draftID, tx.Commit(ctx)
}

// createDraftFromIssued copies a posted or cancelled invoice into a new draft invoice,
// including its header taxes and per-line taxes. The source invoice is left unchanged.
func createDraftFromIssued(ctx context.Context, app *core.App, pool *pgxpool.Pool, kind DetailKind, srcID int64) (int64, error) {
	var header, lines, headerTaxes, lineTaxes, headerCol, lineCol string
	switch kind {
	case KindPosted:
		header, lines = "posted_invoices", "posted_invoice_lines"
		headerTaxes, lineTaxes = "posted_invoice_taxes", "posted_invoice_line_taxes"
		headerCol, lineCol = "posted_invoice_id", "posted_invoice_line_id"
	case KindCancelled:
		header, lines = "cancelled_invoices", "cancelled_invoice_lines"
		headerTaxes, lineTaxes = "cancelled_invoice_taxes", "cancelled_invoice_line_taxes"
		headerCol, lineCol = "cancelled_invoice_id", "cancelled_invoice_line_id"
	default:
		return 0, fmt.Errorf("cannot create a draft invoice from a %s invoice", kind)
	}

	tx, err := pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var dt time.Time
	var delDate *time.Time
	var custID int64
	var num, ref, eway, payRef, remarks string
	var bankAcctID *int64
	err = tx.QueryRow(ctx, fmt.Sprintf(`
		SELECT COALESCE(number, ''), COALESCE(reference, ''), COALESCE(eway_bill_number, ''), COALESCE(payment_reference, ''),
		       bank_account_id, COALESCE(remarks, ''), datetime, delivery_date, transacting_party_id
		FROM finance_invoices.%s WHERE id = $1`, header), srcID).
		Scan(&num, &ref, &eway, &payRef, &bankAcctID, &remarks, &dt, &delDate, &custID)
	if err != nil {
		return 0, err
	}
	if ref == "" {
		ref = num
	}
	var draftID int64
	if err := tx.QueryRow(ctx, `
		INSERT INTO finance_invoices.draft_invoices (
			created_at, updated_at, number, reference, eway_bill_number, payment_reference, bank_account_id, remarks, datetime, delivery_date, transacting_party_id
		) VALUES (now(), now(), NULL, NULLIF($1, ''), NULLIF($2, ''), NULLIF($3, ''), $4, NULLIF($5, ''), $6, $7, $8)
		RETURNING id`, ref, eway, payRef, bankAcctID, remarks, dt, delDate, custID).Scan(&draftID); err != nil {
		return 0, err
	}
	if _, err := tx.Exec(ctx, fmt.Sprintf(`
		INSERT INTO finance_invoices.draft_invoice_taxes (draft_invoice_id, tax_id)
		SELECT $1, tax_id FROM finance_invoices.%s WHERE %s = $2`, headerTaxes, headerCol), draftID, srcID); err != nil {
		return 0, err
	}

	rows, err := tx.Query(ctx, fmt.Sprintf(`SELECT id FROM finance_invoices.%s WHERE %s = $1 ORDER BY id`, lines, headerCol), srcID)
	if err != nil {
		return 0, err
	}
	var srcLineIDs []int64
	for rows.Next() {
		var lid int64
		if err := rows.Scan(&lid); err != nil {
			rows.Close()
			return 0, err
		}
		srcLineIDs = append(srcLineIDs, lid)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}
	for _, srcLineID := range srcLineIDs {
		var draftLineID int64
		if err := tx.QueryRow(ctx, fmt.Sprintf(`
			INSERT INTO finance_invoices.draft_invoice_lines (
				created_at, updated_at, draft_invoice_id, product_id, product_name, product_remarks, hsn_code,
				variable_types, sales_price_formula, rate, quantity, qty_kind, qty_unit, variable_values, pre_tax_amount, remarks
			)
			SELECT now(), now(), $1, product_id, product_name, product_remarks, hsn_code,
			       variable_types, sales_price_formula, rate, quantity, qty_kind, qty_unit, variable_values, pre_tax_amount, remarks
			FROM finance_invoices.%s WHERE id = $2
			RETURNING id`, lines), draftID, srcLineID).Scan(&draftLineID); err != nil {
			return 0, err
		}
		if _, err := tx.Exec(ctx, fmt.Sprintf(`
			INSERT INTO finance_invoices.draft_invoice_line_taxes (draft_invoice_line_id, tax_id)
			SELECT $1, tax_id FROM finance_invoices.%s WHERE %s = $2`, lineTaxes, lineCol), draftLineID, srcLineID); err != nil {
			return 0, err
		}
	}
	if err := runTransitionHooks(ctx, app, tx, kind, srcID, KindDraft, draftID); err != nil {
		return 0, err
	}
	return draftID, tx.Commit(ctx)
}

type postJEOverride struct {
	JournalID int64
	Datetime  time.Time
	Lines     []financeaccounts.JournalLineSpec
}

func previewDraftInvoicePost(ctx context.Context, app *core.App, pool *pgxpool.Pool, draftID int64) (int64, string, time.Time, string, error) {
	evalProd, _ := app.GetItem[financeproducts.EvaluateProductTemplateFunc]("finance_products", "services", "evaluate_template_lines")
	evalTax, _ := app.GetItem[financetaxes.EvaluateTaxFunc]("finance_taxes", "services", "evaluate_tax")

	var dt time.Time
	if err := pool.QueryRow(ctx, `SELECT datetime FROM finance_invoices.draft_invoices WHERE id = $1`, draftID).Scan(&dt); err != nil {
		return 0, "", time.Time{}, "[]", err
	}
	rows, err := pool.Query(ctx, `
		SELECT id, product_id, rate, quantity, variable_values, pre_tax_amount
		FROM finance_invoices.draft_invoice_lines WHERE draft_invoice_id = $1 ORDER BY id`, draftID)
	if err != nil {
		return 0, "", dt, "[]", err
	}
	type previewLine struct {
		id        int64
		prodID    *int64
		rate, qty formula.Decimal
		vars      string
		pre       formula.Decimal
	}
	var dLines []previewLine
	for rows.Next() {
		var dl previewLine
		if err := rows.Scan(&dl.id, &dl.prodID, &dl.rate, &dl.qty, &dl.vars, &dl.pre); err != nil {
			rows.Close()
			return 0, "", dt, "[]", err
		}
		dLines = append(dLines, dl)
	}
	rows.Close()

	var journalID int64
	var items []financecommon.JournalLineItem
	for _, dl := range dLines {
		if dl.prodID != nil && evalProd != nil {
			jid, pEval, err := evalProd(ctx, *dl.prodID, dl.qty, dl.rate, dl.pre, dl.vars)
			if err != nil {
				return 0, "", dt, "[]", err
			}
			if journalID == 0 {
				journalID = jid
			}
			for _, el := range pEval {
				items = append(items, financecommon.JournalLineItem{AccountID: el.AccountID, Amount: el.Amount})
			}
		}
		if evalTax != nil {
			tRows, err := pool.Query(ctx, `SELECT tax_id FROM finance_invoices.draft_invoice_line_taxes WHERE draft_invoice_line_id = $1`, dl.id)
			if err != nil {
				return 0, "", dt, "[]", err
			}
			var tids []int64
			for tRows.Next() {
				var tid int64
				if err := tRows.Scan(&tid); err == nil {
					tids = append(tids, tid)
				}
			}
			tRows.Close()
			for _, tid := range tids {
				_, tEval, err := evalTax(ctx, tid, dl.pre)
				if err != nil {
					return 0, "", dt, "[]", err
				}
				for _, el := range tEval {
					items = append(items, financecommon.JournalLineItem{AccountID: el.AccountID, Amount: el.Amount})
				}
			}
		}
	}
	jDisp, linesJSON, err := financecommon.BuildJournalLinesJSON(ctx, pool, journalID, items)
	return journalID, jDisp, dt, linesJSON, err
}

func postDraftInvoice(ctx context.Context, app *core.App, pool *pgxpool.Pool, draftID int64) (int64, error) {
	return postDraftInvoiceWithJE(ctx, app, pool, draftID, nil)
}

func postDraftInvoiceWithJE(ctx context.Context, app *core.App, pool *pgxpool.Pool, draftID int64, override *postJEOverride) (int64, error) {
	evalProd, _ := app.GetItem[financeproducts.EvaluateProductTemplateFunc]("finance_products", "services", "evaluate_template_lines")
	evalTax, _ := app.GetItem[financetaxes.EvaluateTaxFunc]("finance_taxes", "services", "evaluate_tax")
	createSD, _ := app.GetItem[financeaccounts.CreateSourceDocFunc]("finance_accounts", "services", "create_source_doc")
	insertJE, _ := app.GetItem[financeaccounts.InsertJournalEntryFunc]("finance_accounts", "services", "insert_journal_entry")
	updateSD, _ := app.GetItem[financeaccounts.UpdateSourceDocIDFunc]("finance_accounts", "services", "update_source_doc_id")

	tx, err := pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var dt time.Time
	var delDate *time.Time
	var custID int64
	var num, ref, eway, payRef, remarks string
	var bankAcctID *int64
	err = tx.QueryRow(ctx, `
		SELECT datetime, delivery_date, transacting_party_id, COALESCE(number, ''), COALESCE(reference, ''), COALESCE(eway_bill_number, ''),
		       COALESCE(payment_reference, ''), bank_account_id, COALESCE(remarks, '')
		FROM finance_invoices.draft_invoices WHERE id = $1 FOR UPDATE`, draftID).
		Scan(&dt, &delDate, &custID, &num, &ref, &eway, &payRef, &bankAcctID, &remarks)
	if err != nil {
		return 0, err
	}
	if num == "" {
		var fmtStr string
		_ = tx.QueryRow(ctx, `SELECT COALESCE(NULLIF(invoice_number_format, ''), $1) FROM finance_invoices.invoice_preferences WHERE id = 1`, defaultInvoiceNumFmt).Scan(&fmtStr)
		if fmtStr == "" {
			fmtStr = defaultInvoiceNumFmt
		}
		var seq int64
		if err := tx.QueryRow(ctx, `SELECT nextval('finance_invoices.invoice_number_seq')`).Scan(&seq); err != nil {
			return 0, err
		}
		num, err = financecommon.RenderNumberTemplate(fmtStr, financecommon.NewNumberTemplateData(seq, dt, "INV"))
		if err != nil {
			return 0, err
		}
	}

	type dLine struct {
		id        int64
		prodID    *int64
		prodName  string
		prodRem   *string
		hsn       *int64
		varTypes  string
		spFormula string
		rate, qty formula.Decimal
		qtyKind   string
		qtyUnit   string
		vars      string
		pre       formula.Decimal
		remarks   string
		taxIDs    []int64
	}
	rows, err := tx.Query(ctx, `
		SELECT id, product_id, product_name, product_remarks, hsn_code, variable_types, sales_price_formula, rate, quantity, qty_kind, qty_unit, variable_values, pre_tax_amount, COALESCE(remarks, '')
		FROM finance_invoices.draft_invoice_lines WHERE draft_invoice_id = $1 ORDER BY id`, draftID)
	if err != nil {
		return 0, err
	}
	var dLines []dLine
	for rows.Next() {
		var dl dLine
		if err := rows.Scan(&dl.id, &dl.prodID, &dl.prodName, &dl.prodRem, &dl.hsn, &dl.varTypes, &dl.spFormula, &dl.rate, &dl.qty, &dl.qtyKind, &dl.qtyUnit, &dl.vars, &dl.pre, &dl.remarks); err != nil {
			rows.Close()
			return 0, err
		}
		dLines = append(dLines, dl)
	}
	rows.Close()
	if len(dLines) == 0 {
		return 0, errors.New("cannot post an invoice with no lines")
	}

	var journalID int64
	var jeLines []financeaccounts.JournalLineSpec
	for i := range dLines {
		dl := &dLines[i]
		tRows, err := tx.Query(ctx, `SELECT tax_id FROM finance_invoices.draft_invoice_line_taxes WHERE draft_invoice_line_id = $1`, dl.id)
		if err != nil {
			return 0, err
		}
		for tRows.Next() {
			var tid int64
			if err := tRows.Scan(&tid); err == nil {
				dl.taxIDs = append(dl.taxIDs, tid)
			}
		}
		tRows.Close()
		if dl.prodID != nil && evalProd != nil {
			jid, pEval, err := evalProd(ctx, *dl.prodID, dl.qty, dl.rate, dl.pre, dl.vars)
			if err != nil {
				return 0, err
			}
			if journalID == 0 {
				journalID = jid
			}
			for _, el := range pEval {
				jeLines = append(jeLines, financeaccounts.JournalLineSpec{AccountID: el.AccountID, Amount: el.Amount})
			}
		}
		if evalTax != nil {
			for _, tid := range dl.taxIDs {
				_, tEval, err := evalTax(ctx, tid, dl.pre)
				if err != nil {
					return 0, err
				}
				for _, el := range tEval {
					jeLines = append(jeLines, financeaccounts.JournalLineSpec{AccountID: el.AccountID, Amount: el.Amount})
				}
			}
		}
	}

	if override != nil {
		journalID = override.JournalID
		dt = override.Datetime
		jeLines = override.Lines
	}
	if journalID <= 0 {
		return 0, errors.New("choose a journal for the entry; no product supplies one")
	}

	sdID, err := createSD(ctx, tx, PostedInvoiceSourceDocType, 0)
	if err != nil {
		return 0, err
	}
	jeID, itemIDs, err := insertJE(ctx, tx, dt, sdID, journalID, jeLines)
	if err != nil {
		return 0, err
	}
	var postedID int64
	if err := tx.QueryRow(ctx, `
		INSERT INTO finance_invoices.posted_invoices (
			created_at, updated_at, posted_at, number, reference, eway_bill_number, payment_reference, bank_account_id, remarks,
			journal_id, datetime, delivery_date, transacting_party_id, journal_entry_id
		) VALUES (now(), now(), now(), $1, NULLIF($2, ''), NULLIF($3, ''), NULLIF($4, ''), $5, NULLIF($6, ''), $7, $8, $9, $10, $11)
		RETURNING id`,
		num, ref, eway, payRef, bankAcctID, remarks, journalID, dt, delDate, custID, jeID,
	).Scan(&postedID); err != nil {
		return 0, err
	}
	firstItemID := itemIDs[0]
	for _, dl := range dLines {
		var pLineID int64
		if err := tx.QueryRow(ctx, `
			INSERT INTO finance_invoices.posted_invoice_lines (
				created_at, updated_at, posted_invoice_id, product_id, product_name, product_remarks, hsn_code,
				variable_types, sales_price_formula, rate, quantity, qty_kind, qty_unit, variable_values, pre_tax_amount, remarks, journal_entry_item_id
			) VALUES (now(), now(), $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, NULLIF($14, ''), $15) RETURNING id`,
			postedID, dl.prodID, dl.prodName, dl.prodRem, dl.hsn, dl.varTypes, dl.spFormula,
			dl.rate.NumericValue(), dl.qty.NumericValue(), dl.qtyKind, dl.qtyUnit, dl.vars, dl.pre.NumericValue(), dl.remarks, firstItemID,
		).Scan(&pLineID); err != nil {
			return 0, err
		}
		for _, tid := range dl.taxIDs {
			if _, err := tx.Exec(ctx, `INSERT INTO finance_invoices.posted_invoice_line_taxes (posted_invoice_line_id, tax_id) VALUES ($1, $2) ON CONFLICT DO NOTHING`, pLineID, tid); err != nil {
				return 0, err
			}
		}
	}
	if err := updateSD(ctx, tx, sdID, postedID); err != nil {
		return 0, err
	}
	if err := runTransitionHooks(ctx, app, tx, KindDraft, draftID, KindPosted, postedID); err != nil {
		return 0, err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM finance_invoices.draft_invoices WHERE id = $1`, draftID); err != nil {
		return 0, err
	}
	return postedID, tx.Commit(ctx)
}

func cancelPostedInvoice(ctx context.Context, app *core.App, pool *pgxpool.Pool, postedID int64, reason string) (int64, error) {
	createCN, ok := app.GetItem[financecreditnotes.CreateCreditNoteFunc]("finance_creditnotes", "services", "create_credit_note")
	if !ok || createCN == nil {
		return 0, errors.New("finance_creditnotes.services.create_credit_note not available")
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var postedAt *time.Time
	var dt time.Time
	var delDate *time.Time
	var jid, custID, jeID int64
	var num, ref, eway, payRef, remarks string
	var bankAcctID *int64
	err = tx.QueryRow(ctx, `
		SELECT posted_at, number, COALESCE(reference, ''), COALESCE(eway_bill_number, ''), COALESCE(payment_reference, ''),
		       bank_account_id, COALESCE(remarks, ''), journal_id, datetime, delivery_date, transacting_party_id, journal_entry_id
		FROM finance_invoices.posted_invoices WHERE id = $1 FOR UPDATE`, postedID).
		Scan(&postedAt, &num, &ref, &eway, &payRef, &bankAcctID, &remarks, &jid, &dt, &delDate, &custID, &jeID)
	if err != nil {
		return 0, err
	}
	cnID, _, err := createCN(ctx, tx, financecreditnotes.CreateCreditNoteInput{
		Datetime:               time.Now().UTC(),
		Reason:                 reason,
		OriginalNoteNumber:     num,
		OriginalNoteDate:       &dt,
		ReversedJournalEntryID: jeID,
	})
	if err != nil {
		return 0, err
	}
	var cancelledID int64
	if err := tx.QueryRow(ctx, `
		INSERT INTO finance_invoices.cancelled_invoices (
			created_at, updated_at, posted_invoice_id, posted_at, cancelled_at, number, reference, eway_bill_number, payment_reference, bank_account_id, remarks,
			credit_note_id, journal_id, datetime, delivery_date, transacting_party_id
		) VALUES (now(), now(), $1, $2, now(), $3, NULLIF($4, ''), NULLIF($5, ''), NULLIF($6, ''), $7, NULLIF($8, ''), $9, $10, $11, $12, $13)
		RETURNING id`,
		postedID, postedAt, num, ref, eway, payRef, bankAcctID, remarks, cnID, jid, dt, delDate, custID,
	).Scan(&cancelledID); err != nil {
		return 0, err
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO finance_invoices.cancelled_invoice_lines (
			created_at, updated_at, cancelled_invoice_id, product_id, product_name, product_remarks, hsn_code,
			variable_types, sales_price_formula, rate, quantity, qty_kind, qty_unit, variable_values, pre_tax_amount, remarks, journal_entry_item_id
		)
		SELECT now(), now(), $1, product_id, product_name, product_remarks, hsn_code,
		       variable_types, sales_price_formula, rate, quantity, qty_kind, qty_unit, variable_values, pre_tax_amount, remarks, journal_entry_item_id
		FROM finance_invoices.posted_invoice_lines WHERE posted_invoice_id = $2`, cancelledID, postedID); err != nil {
		return 0, err
	}
	if err := runTransitionHooks(ctx, app, tx, KindPosted, postedID, KindCancelled, cancelledID); err != nil {
		return 0, err
	}
	return cancelledID, tx.Commit(ctx)
}

func resetPostedToDraft(ctx context.Context, app *core.App, pool *pgxpool.Pool, postedID int64) (int64, error) {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var dt time.Time
	var delDate *time.Time
	var custID, jeID int64
	var num, ref, eway, payRef, remarks string
	var bankAcctID *int64
	err = tx.QueryRow(ctx, `
		SELECT number, COALESCE(reference, ''), COALESCE(eway_bill_number, ''), COALESCE(payment_reference, ''),
		       bank_account_id, COALESCE(remarks, ''), datetime, delivery_date, transacting_party_id, journal_entry_id
		FROM finance_invoices.posted_invoices WHERE id = $1 FOR UPDATE`, postedID).
		Scan(&num, &ref, &eway, &payRef, &bankAcctID, &remarks, &dt, &delDate, &custID, &jeID)
	if err != nil {
		return 0, err
	}
	var draftID int64
	if err := tx.QueryRow(ctx, `
		INSERT INTO finance_invoices.draft_invoices (
			created_at, updated_at, number, reference, eway_bill_number, payment_reference, bank_account_id, remarks, datetime, delivery_date, transacting_party_id
		) VALUES (now(), now(), $1, NULLIF($2, ''), NULLIF($3, ''), NULLIF($4, ''), $5, NULLIF($6, ''), $7, $8, $9)
		RETURNING id`, num, ref, eway, payRef, bankAcctID, remarks, dt, delDate, custID).Scan(&draftID); err != nil {
		return 0, err
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO finance_invoices.draft_invoice_lines (
			created_at, updated_at, draft_invoice_id, product_id, product_name, product_remarks, hsn_code,
			variable_types, sales_price_formula, rate, quantity, qty_kind, qty_unit, variable_values, pre_tax_amount, remarks
		)
		SELECT now(), now(), $1, product_id, product_name, product_remarks, hsn_code,
		       variable_types, sales_price_formula, rate, quantity, qty_kind, qty_unit, variable_values, pre_tax_amount, remarks
		FROM finance_invoices.posted_invoice_lines WHERE posted_invoice_id = $2`, draftID, postedID); err != nil {
		return 0, err
	}
	if err := runTransitionHooks(ctx, app, tx, KindPosted, postedID, KindDraft, draftID); err != nil {
		return 0, err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM finance_invoices.posted_invoices WHERE id = $1`, postedID); err != nil {
		return 0, err
	}
	// The journal entry can only be deleted once the posted invoice's delete is
	// committed. delete_mutable_journal_entry runs in its own transaction, and its
	// DELETE blocks on the foreign keys from the posted invoice rows that this
	// transaction has deleted but not committed, so calling it before the commit
	// hangs the request forever.
	if err := tx.Commit(ctx); err != nil {
		return 0, err
	}
	if delJE, ok := app.GetItem[financeaccounts.DeleteMutableJournalEntryFunc]("finance_accounts", "services", "delete_mutable_journal_entry"); ok && delJE != nil {
		if err := delJE(ctx, jeID); err != nil {
			log.Printf("finance_invoices: reset posted invoice %d to draft %d: journal entry %d not deleted: %v", postedID, draftID, jeID, err)
		}
	}
	return draftID, nil
}

func previewInvoicePayment(ctx context.Context, app *core.App, pool *pgxpool.Pool, postedID int64) (remaining formula.Decimal, journalID int64, journalDisplay, linesJSON string, err error) {
	invoiceTotal, err := financecommon.ComputeDocumentGrandTotal(
		ctx, pool, postedID,
		"finance_invoices.posted_invoice_lines", "posted_invoice_id",
		"finance_invoices.posted_invoice_line_taxes", "posted_invoice_line_id",
		"finance_invoices.posted_invoice_taxes", "posted_invoice_id",
	)
	if err != nil {
		return formula.Decimal{}, 0, "", "[]", err
	}
	var prevPaid formula.Decimal
	if err := pool.QueryRow(ctx, `
		SELECT COALESCE(SUM(p.amount), 0)
		FROM finance_invoices.partially_paid_invoices pp
		JOIN finance_payments.payments p ON p.id = pp.payment_id
		WHERE pp.posted_invoice_id = $1`, postedID).Scan(&prevPaid); err != nil {
		return formula.Decimal{}, 0, "", "[]", err
	}
	remaining = invoiceTotal.Sub(prevPaid)
	if remaining.Sign() <= 0 {
		return remaining, 0, "", "[]", nil
	}
	suggestFn, ok := app.GetItem[financepayments.SuggestPaymentLinesFunc]("finance_payments", "services", "suggest_payment_lines")
	if !ok || suggestFn == nil {
		return remaining, 0, "", "[]", nil
	}
	jid, lines, err := suggestFn(ctx, remaining, nil)
	if err != nil {
		return remaining, 0, "", "[]", nil
	}
	items := make([]financecommon.JournalLineItem, 0, len(lines))
	for _, ln := range lines {
		items = append(items, financecommon.JournalLineItem{AccountID: ln.AccountID, Amount: ln.Amount})
	}
	jDisp, lJSON, _ := financecommon.BuildJournalLinesJSON(ctx, pool, jid, items)
	return remaining, jid, jDisp, lJSON, nil
}

func payPostedInvoice(ctx context.Context, app *core.App, pool *pgxpool.Pool, postedID int64, amount formula.Decimal, dt time.Time) (int64, error) {
	return payPostedInvoiceWithJE(ctx, app, pool, postedID, amount, dt, nil, 0, nil)
}

func payPostedInvoiceWithJE(ctx context.Context, app *core.App, pool *pgxpool.Pool, postedID int64, amount formula.Decimal, dt time.Time, taxIDs []int64, journalID int64, journalLines []financeaccounts.JournalLineSpec) (int64, error) {
	createPay, ok := app.GetItem[financepayments.CreatePaymentFunc]("finance_payments", "services", "create_payment")
	if !ok || createPay == nil {
		return 0, errors.New("finance_payments.services.create_payment not available")
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var custID int64
	if err := tx.QueryRow(ctx, `SELECT transacting_party_id FROM finance_invoices.posted_invoices WHERE id = $1 FOR UPDATE`, postedID).Scan(&custID); err != nil {
		return 0, err
	}
	var paidAlready bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM finance_invoices.paid_invoices WHERE posted_invoice_id = $1)`, postedID).Scan(&paidAlready); err != nil {
		return 0, err
	}
	if paidAlready {
		return 0, errors.New("invoice is already fully paid")
	}
	invoiceTotal, err := financecommon.ComputeDocumentGrandTotal(
		ctx, tx, postedID,
		"finance_invoices.posted_invoice_lines", "posted_invoice_id",
		"finance_invoices.posted_invoice_line_taxes", "posted_invoice_line_id",
		"finance_invoices.posted_invoice_taxes", "posted_invoice_id",
	)
	if err != nil {
		return 0, err
	}
	var prevPaid formula.Decimal
	if err := tx.QueryRow(ctx, `
		SELECT COALESCE(SUM(p.amount), 0)
		FROM finance_invoices.partially_paid_invoices pp
		JOIN finance_payments.payments p ON p.id = pp.payment_id
		WHERE pp.posted_invoice_id = $1`, postedID).Scan(&prevPaid); err != nil {
		return 0, err
	}
	remaining := invoiceTotal.Sub(prevPaid)
	if amount.Cmp(remaining) > 0 {
		return 0, fmt.Errorf("payment amount %s exceeds remaining balance %s", amount.String(), remaining.String())
	}
	payID, _, err := createPay(ctx, tx, financepayments.CreatePaymentInput{
		TransactingPartyID: custID,
		Amount:             amount,
		Datetime:           dt,
		TaxIDs:             taxIDs,
		JournalID:          journalID,
		JournalLines:       journalLines,
	})
	if err != nil {
		return 0, err
	}
	if amount.Cmp(remaining) == 0 {
		if _, err := tx.Exec(ctx, `INSERT INTO finance_invoices.paid_invoices (created_at, updated_at, payment_id, posted_invoice_id) VALUES (now(), now(), $1, $2)`, payID, postedID); err != nil {
			return 0, err
		}
	} else {
		if _, err := tx.Exec(ctx, `INSERT INTO finance_invoices.partially_paid_invoices (created_at, updated_at, payment_id, posted_invoice_id) VALUES (now(), now(), $1, $2)`, payID, postedID); err != nil {
			return 0, err
		}
	}
	return payID, tx.Commit(ctx)
}

func searchInvoices(ctx context.Context, pool *pgxpool.Pool, tab, query string, limit int) ([]InvoiceSummary, error) {
	return searchInvoicesSorted(ctx, pool, tab, query, "id", "desc", limit)
}

func searchInvoicesSorted(ctx context.Context, pool *pgxpool.Pool, tab, query, sortKey, sortDir string, limit int) ([]InvoiceSummary, error) {
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	return searchInvoicesPage(ctx, pool, tab, invoiceFilter{Needle: pgdb.LikePattern(query)}, 0, sortKey, sortDir, limit, 0)
}

// invoiceFilter narrows an invoice list by its search box. Plain text is a substring match on the
// number (Needle); field syntax such as reference:ABC is evaluated by the tab's model into SubSQL.
type invoiceFilter struct {
	Needle  string
	SubSQL  string
	SubArgs []any
}

func invoiceModelKey(tab string) string {
	switch tab {
	case "quotations":
		return "quotation"
	case "posted":
		return "posted"
	case "cancelled":
		return "cancelled"
	default:
		return "draft"
	}
}

func invoiceTabModel(tab string) *pgdb.Model {
	return invoiceModel(invoiceModelKey(tab))
}

// invoicePlainSQL is the plain-text match over every text column of tab's table, qualified by alias.
// It uses the LIKE pattern in $1.
func invoicePlainSQL(tab, alias string) string {
	return invoiceTabModel(tab).PlainTextMatch(alias, 1)
}

// invoiceSearchSchema is the autocomplete schema for tab's search box.
func invoiceSearchSchema(app *core.App, tab string) string {
	return financecommon.LuceneSchemaJSON(hubSearchModel(app, tab))
}

// newInvoiceFilter builds the filter for query. A query the user must fix returns a
// financecommon.SearchError.
func newInvoiceFilter(ctx context.Context, app *core.App, pool *pgxpool.Pool, tab, query string) (invoiceFilter, error) {
	query = strings.TrimSpace(query)
	if query == "" || !financecommon.IsLuceneQuery(query) {
		return invoiceFilter{Needle: pgdb.LikePattern(query)}, nil
	}
	sub, args, err := financecommon.LuceneIDSubquery(ctx, pool, hubSearchModel(app, tab), query)
	if err != nil {
		return invoiceFilter{}, err
	}
	return invoiceFilter{SubSQL: sub, SubArgs: args}, nil
}

// apply adds the Lucene id restriction after the party clause of sqlStr, whose first paramBase
// placeholders are taken, and returns the extra arguments.
func (f invoiceFilter) apply(sqlStr, tab string, paramBase int) (string, []any) {
	if f.SubSQL == "" {
		return sqlStr, nil
	}
	alias := map[string]string{"quotations": "q", "posted": "p", "cancelled": "c"}[tab]
	if alias == "" {
		alias = "d"
	}
	partyParam := "$2"
	if paramBase == 4 {
		partyParam = "$4"
	}
	clause := fmt.Sprintf("AND (%s::bigint = 0 OR %s.transacting_party_id = %s)", partyParam, alias, partyParam)
	extra := fmt.Sprintf("\n\t\t\t  AND %s.id IN (%s)", alias, financecommon.ShiftPlaceholders(f.SubSQL, paramBase))
	return strings.Replace(sqlStr, clause, clause+extra, 1), f.SubArgs
}

// countInvoices returns how many invoices of tab match query, ignoring paging. A positive partyID
// keeps only that transacting party's invoices.
func countInvoices(ctx context.Context, pool *pgxpool.Pool, tab string, f invoiceFilter, partyID int64) (int64, error) {
	var sqlStr string
	switch tab {
	case "quotations":
		sqlStr = `SELECT COUNT(*) FROM finance_invoices.quotation_invoices q
			WHERE ($1 = '' OR ` + invoicePlainSQL(tab, "q") + `)
			  AND ($2::bigint = 0 OR q.transacting_party_id = $2)`
	case "posted":
		sqlStr = `SELECT COUNT(*) FROM finance_invoices.posted_invoices p
			WHERE NOT EXISTS (SELECT 1 FROM finance_invoices.cancelled_invoices c WHERE c.posted_invoice_id = p.id)
			  AND ($1 = '' OR ` + invoicePlainSQL(tab, "p") + `)
			  AND ($2::bigint = 0 OR p.transacting_party_id = $2)`
	case "cancelled":
		sqlStr = `SELECT COUNT(*) FROM finance_invoices.cancelled_invoices c
			WHERE ($1 = '' OR ` + invoicePlainSQL(tab, "c") + `)
			  AND ($2::bigint = 0 OR c.transacting_party_id = $2)`
	default:
		sqlStr = `SELECT COUNT(*) FROM finance_invoices.draft_invoices d
			WHERE ($1 = '' OR ` + invoicePlainSQL(tab, "d") + `)
			  AND ($2::bigint = 0 OR d.transacting_party_id = $2)`
	}
	sqlStr, extra := f.apply(sqlStr, tab, 2)
	args := append([]any{f.Needle, partyID}, extra...)
	var n int64
	if err := pool.QueryRow(ctx, sqlStr, args...).Scan(&n); err != nil {
		return 0, err
	}
	return n, nil
}

// searchInvoicesPage returns one page of invoices of tab: limit rows after skipping offset.
func searchInvoicesPage(ctx context.Context, pool *pgxpool.Pool, tab string, f invoiceFilter, partyID int64, sortKey, sortDir string, limit, offset int) ([]InvoiceSummary, error) {
	if limit < 1 {
		limit = 1
	}
	if offset < 0 {
		offset = 0
	}
	dir := "DESC"
	if strings.EqualFold(sortDir, "asc") {
		dir = "ASC"
	}
	totalExprFor := func(alias, lineTable, lineFK, lineTaxTable, lineTaxFK, hdrTaxTable, hdrFK string) string {
		return financecommon.GrandTotalSQLExpr(alias, lineTable, lineFK, lineTaxTable, lineTaxFK, hdrTaxTable, hdrFK)
	}
	orderExpr := func(alias string, nullableNum bool, totalExpr string) string {
		switch sortKey {
		case "number":
			if nullableNum {
				return fmt.Sprintf("COALESCE(%s.number, '#' || %s.id::text) COLLATE public.natural_sort %s, %s.id %s", alias, alias, dir, alias, dir)
			}
			return fmt.Sprintf("%s.number %s, %s.id %s", alias, dir, alias, dir)
		case "transacting_party":
			return fmt.Sprintf("MAX(CASE WHEN cust.is_individual THEN COALESCE(cust_ct.name, '') ELSE COALESCE(cust_co.name, '') END) %s, %s.id %s", dir, alias, dir)
		case "date":
			return fmt.Sprintf("%s.datetime %s, %s.id %s", alias, dir, alias, dir)
		case "delivery_date":
			return fmt.Sprintf("%s.delivery_date %s NULLS LAST, %s.id %s", alias, dir, alias, dir)
		case "reference":
			return fmt.Sprintf("COALESCE(%s.reference, '') %s, %s.id %s", alias, dir, alias, dir)
		case "eway_bill_number":
			return fmt.Sprintf("COALESCE(%s.eway_bill_number, '') %s, %s.id %s", alias, dir, alias, dir)
		case "payment_reference":
			return fmt.Sprintf("COALESCE(%s.payment_reference, '') %s, %s.id %s", alias, dir, alias, dir)
		case "bank_account":
			return fmt.Sprintf("MAX(COALESCE(ba.name, '')) %s, %s.id %s", dir, alias, dir)
		case "remarks":
			return fmt.Sprintf("COALESCE(%s.remarks, '') %s, %s.id %s", alias, dir, alias, dir)
		case "total":
			return fmt.Sprintf("%s %s, %s.id %s", totalExpr, dir, alias, dir)
		default:
			return fmt.Sprintf("%s.id %s", alias, dir)
		}
	}
	extraJoins := func(alias string) string {
		j := fmt.Sprintf(` LEFT JOIN bank_accounts.bank_accounts ba ON ba.id = %s.bank_account_id LEFT JOIN bank_accounts.banks bk ON bk.ifsc = ba.ifsc_code`, alias)
		if sortKey == "transacting_party" {
			j += fmt.Sprintf(`
			LEFT JOIN transacting_party.transacting_parties cust ON cust.id = %s.transacting_party_id
			LEFT JOIN companies.companies cust_co ON cust_co.id = cust.company_id
			LEFT JOIN contacts.contacts cust_ct ON cust_ct.id = cust.individual_id`, alias)
		}
		return j
	}
	var sqlStr string
	switch tab {
	case "quotations":
		tot := totalExprFor("q", "finance_invoices.quotation_invoice_lines", "quotation_invoice_id", "finance_invoices.quotation_invoice_line_taxes", "quotation_invoice_line_id", "finance_invoices.quotation_invoice_taxes", "quotation_invoice_id")
		sqlStr = fmt.Sprintf(`SELECT q.id, 'quotations', COALESCE(q.number, '#' || q.id::text), q.transacting_party_id, q.datetime, q.delivery_date,
			       COALESCE(q.reference, ''), COALESCE(q.eway_bill_number, ''), COALESCE(q.payment_reference, ''), q.bank_account_id, MAX(COALESCE(ba.name, '')), MAX(COALESCE(ba.account_number, '')), MAX(COALESCE(bk.bank_name, '')), COALESCE(q.remarks, ''),
			       %s
			FROM finance_invoices.quotation_invoices q
			LEFT JOIN finance_invoices.quotation_invoice_lines l ON l.quotation_invoice_id = q.id%s
			WHERE ($1 = '' OR `+invoicePlainSQL(tab, "q")+`)
			  AND ($4::bigint = 0 OR q.transacting_party_id = $4)
			GROUP BY q.id ORDER BY %s LIMIT $2 OFFSET $3`, tot, extraJoins("q"), orderExpr("q", true, tot))
	case "posted":
		tot := totalExprFor("p", "finance_invoices.posted_invoice_lines", "posted_invoice_id", "finance_invoices.posted_invoice_line_taxes", "posted_invoice_line_id", "finance_invoices.posted_invoice_taxes", "posted_invoice_id")
		sqlStr = fmt.Sprintf(`SELECT p.id, 'posted', p.number, p.transacting_party_id, p.datetime, p.delivery_date,
			       COALESCE(p.reference, ''), COALESCE(p.eway_bill_number, ''), COALESCE(p.payment_reference, ''), p.bank_account_id, MAX(COALESCE(ba.name, '')), MAX(COALESCE(ba.account_number, '')), MAX(COALESCE(bk.bank_name, '')), COALESCE(p.remarks, ''),
			       %s
			FROM finance_invoices.posted_invoices p
			LEFT JOIN finance_invoices.posted_invoice_lines l ON l.posted_invoice_id = p.id%s
			WHERE NOT EXISTS (SELECT 1 FROM finance_invoices.cancelled_invoices c WHERE c.posted_invoice_id = p.id)
			  AND ($1 = '' OR `+invoicePlainSQL(tab, "p")+`)
			  AND ($4::bigint = 0 OR p.transacting_party_id = $4)
			GROUP BY p.id ORDER BY %s LIMIT $2 OFFSET $3`, tot, extraJoins("p"), orderExpr("p", false, tot))
	case "cancelled":
		tot := totalExprFor("c", "finance_invoices.cancelled_invoice_lines", "cancelled_invoice_id", "finance_invoices.cancelled_invoice_line_taxes", "cancelled_invoice_line_id", "finance_invoices.cancelled_invoice_taxes", "cancelled_invoice_id")
		sqlStr = fmt.Sprintf(`SELECT c.id, 'cancelled', c.number, c.transacting_party_id, c.datetime, c.delivery_date,
			       COALESCE(c.reference, ''), COALESCE(c.eway_bill_number, ''), COALESCE(c.payment_reference, ''), c.bank_account_id, MAX(COALESCE(ba.name, '')), MAX(COALESCE(ba.account_number, '')), MAX(COALESCE(bk.bank_name, '')), COALESCE(c.remarks, ''),
			       %s
			FROM finance_invoices.cancelled_invoices c
			LEFT JOIN finance_invoices.cancelled_invoice_lines l ON l.cancelled_invoice_id = c.id%s
			WHERE ($1 = '' OR `+invoicePlainSQL(tab, "c")+`)
			  AND ($4::bigint = 0 OR c.transacting_party_id = $4)
			GROUP BY c.id ORDER BY %s LIMIT $2 OFFSET $3`, tot, extraJoins("c"), orderExpr("c", false, tot))
	default:
		tot := totalExprFor("d", "finance_invoices.draft_invoice_lines", "draft_invoice_id", "finance_invoices.draft_invoice_line_taxes", "draft_invoice_line_id", "finance_invoices.draft_invoice_taxes", "draft_invoice_id")
		sqlStr = fmt.Sprintf(`SELECT d.id, 'drafts', COALESCE(d.number, '#' || d.id::text), d.transacting_party_id, d.datetime, d.delivery_date,
			       COALESCE(d.reference, ''), COALESCE(d.eway_bill_number, ''), COALESCE(d.payment_reference, ''), d.bank_account_id, MAX(COALESCE(ba.name, '')), MAX(COALESCE(ba.account_number, '')), MAX(COALESCE(bk.bank_name, '')), COALESCE(d.remarks, ''),
			       %s
			FROM finance_invoices.draft_invoices d
			LEFT JOIN finance_invoices.draft_invoice_lines l ON l.draft_invoice_id = d.id%s
			WHERE ($1 = '' OR `+invoicePlainSQL(tab, "d")+`)
			  AND ($4::bigint = 0 OR d.transacting_party_id = $4)
			GROUP BY d.id ORDER BY %s LIMIT $2 OFFSET $3`, tot, extraJoins("d"), orderExpr("d", true, tot))
	}
	sqlStr, extra := f.apply(sqlStr, tab, 4)
	rows, err := pool.Query(ctx, sqlStr, append([]any{f.Needle, limit, offset, partyID}, extra...)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []InvoiceSummary
	for rows.Next() {
		var s InvoiceSummary
		var baName, baNum, baBank string
		if err := rows.Scan(&s.ID, &s.Kind, &s.Number, &s.TransactingPartyID, &s.Datetime, &s.DeliveryDate, &s.Reference, &s.EWayBillNumber, &s.PaymentReference, &s.BankAccountID, &baName, &baNum, &baBank, &s.Remarks, &s.Total); err != nil {
			return nil, err
		}
		s.BankAccount = financecommon.FormatBankAccountLabel(baName, baNum, baBank)
		out = append(out, s)
	}
	return out, rows.Err()
}

func poolFromBus(app *core.App) (*pgxpool.Pool, error) {
	pool, ok := app.GetItem[*pgxpool.Pool]("db", "pg")
	if !ok || pool == nil {
		return nil, errors.New("db.pg not found in the app bus; is lariv.pgdb installed?")
	}
	return pool, nil
}
