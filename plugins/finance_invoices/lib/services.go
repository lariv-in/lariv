package lib

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lariv-in/lariv/core"
	financeaccounts "github.com/lariv-in/lariv/plugins/finance_accounts/lib"
	financecommon "github.com/lariv-in/lariv/plugins/finance_common/lib"
	financecreditnotes "github.com/lariv-in/lariv/plugins/finance_creditnotes/lib"
	financecustomers "github.com/lariv-in/lariv/plugins/finance_customers/lib"
	financepayments "github.com/lariv-in/lariv/plugins/finance_payments/lib"
	financeproducts "github.com/lariv-in/lariv/plugins/finance_products/lib"
	financetaxes "github.com/lariv-in/lariv/plugins/finance_taxes/lib"
	formula "github.com/lariv-in/lariv/plugins/lariv_formula/lib"
)

func installServices(app *core.App) {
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

	app.SetItem(financecustomers.StatementEntriesFunc(func(ctx context.Context, customerID int64) ([]financecustomers.StatementEntry, error) {
		pool, err := poolFromBus(app)
		if err != nil {
			return nil, err
		}
		rows, err := pool.Query(ctx, `
			SELECT p.datetime, p.number, COALESCE(SUM(l.pre_tax_amount), 0)
			FROM finance_invoices.posted_invoices p
			LEFT JOIN finance_invoices.posted_invoice_lines l ON l.posted_invoice_id = p.id
			WHERE p.customer_id = $1
			  AND NOT EXISTS (SELECT 1 FROM finance_invoices.cancelled_invoices c WHERE c.posted_invoice_id = p.id)
			GROUP BY p.id ORDER BY p.datetime ASC, p.id ASC`, customerID)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		var out []financecustomers.StatementEntry
		for rows.Next() {
			var e financecustomers.StatementEntry
			if err := rows.Scan(&e.Date, &e.Number, &e.Debit); err != nil {
				return nil, err
			}
			e.Description = "Invoice"
			out = append(out, e)
		}
		return out, rows.Err()
	}), busNamespace, "services", "statement_entries")
}

func createInvoiceDoc(ctx context.Context, app *core.App, pool *pgxpool.Pool, kind string, in InvoiceInput) (int64, error) {
	if in.CustomerID <= 0 {
		return 0, errors.New("customer is required")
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
	if kind == "quotation" {
		hdrTable = "finance_invoices.quotation_invoices"
	}
	var id int64
	err = tx.QueryRow(ctx, fmt.Sprintf(`
		INSERT INTO %s (
			created_at, updated_at, number, reference, eway_bill_number, payment_reference, bank_account, remarks, datetime, delivery_date, customer_id
		) VALUES (now(), now(), NULLIF($1, ''), NULLIF($2, ''), NULLIF($3, ''), NULLIF($4, ''), NULLIF($5, ''), NULLIF($6, ''), $7, $8, $9)
		RETURNING id`, hdrTable),
		strings.TrimSpace(in.Number), strings.TrimSpace(in.Reference), strings.TrimSpace(in.EwayBillNumber),
		strings.TrimSpace(in.PaymentReference), strings.TrimSpace(in.BankAccount), strings.TrimSpace(in.Remarks),
		in.Datetime, in.DeliveryDate, in.CustomerID,
	).Scan(&id)
	if err != nil {
		return 0, err
	}
	if err := insertInvoiceDocLines(ctx, tx, kind, id, in, getProd, priceFn); err != nil {
		return 0, err
	}
	return id, tx.Commit(ctx)
}

func updateInvoiceDoc(ctx context.Context, app *core.App, pool *pgxpool.Pool, kind string, id int64, in InvoiceInput) error {
	if in.CustomerID <= 0 {
		return errors.New("customer is required")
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
		payment_reference = NULLIF($4, ''), bank_account = NULLIF($5, ''), remarks = NULLIF($6, ''), datetime = $7, delivery_date = $8, customer_id = $9
		WHERE id = $10`, hdrTable),
		strings.TrimSpace(in.Number), strings.TrimSpace(in.Reference), strings.TrimSpace(in.EwayBillNumber),
		strings.TrimSpace(in.PaymentReference), strings.TrimSpace(in.BankAccount), strings.TrimSpace(in.Remarks),
		in.Datetime, in.DeliveryDate, in.CustomerID, id,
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
		if l.ProductID <= 0 {
			return errors.New("line product is required")
		}
		if l.Quantity.Sign() <= 0 {
			return errors.New("line quantity must be positive")
		}
		prodName := fmt.Sprintf("Product #%d", l.ProductID)
		var prodRem *string
		var hsn *int64
		var varTypes, spFormula = "{}", ""
		if getProd != nil {
			p, err := getProd(ctx, l.ProductID)
			if err != nil {
				return err
			}
			prodName = p.Name
			prodRem = p.Remarks
			hsn = p.HSNCode
			varTypes = p.Variables
			spFormula = p.SalesPriceFormula
		}
		vars := strings.TrimSpace(l.VariableValues)
		if vars == "" {
			vars = "{}"
		}
		unitRate := l.Rate
		preTax := l.Quantity.Mul(l.Rate)
		if priceFn != nil {
			u, p, err := priceFn(ctx, l.ProductID, l.Quantity, l.Rate, vars)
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
				variable_types, sales_price_formula, rate, quantity, variable_values, pre_tax_amount, remarks
			) VALUES (now(), now(), $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, NULLIF($12, '')) RETURNING id`, lineTable, fkCol),
			docID, l.ProductID, prodName, prodRem, hsn, varTypes, spFormula,
			unitRate.NumericValue(), l.Quantity.NumericValue(), vars, preTax.NumericValue(), strings.TrimSpace(l.Remarks),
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

func postDraftInvoice(ctx context.Context, app *core.App, pool *pgxpool.Pool, draftID int64) (int64, error) {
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
	var num, ref, eway, payRef, bankAcct, remarks string
	err = tx.QueryRow(ctx, `
		SELECT datetime, delivery_date, customer_id, COALESCE(number, ''), COALESCE(reference, ''), COALESCE(eway_bill_number, ''),
		       COALESCE(payment_reference, ''), COALESCE(bank_account, ''), COALESCE(remarks, '')
		FROM finance_invoices.draft_invoices WHERE id = $1 FOR UPDATE`, draftID).
		Scan(&dt, &delDate, &custID, &num, &ref, &eway, &payRef, &bankAcct, &remarks)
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
		fy := financecommon.FiscalYearForTime(dt)
		num = strings.NewReplacer(
			"{{FISCAL_CODE}}", fy.Code,
			"{{YYYY}}", fmt.Sprintf("%04d", dt.UTC().Year()),
			"{{YY}}", fmt.Sprintf("%02d", dt.UTC().Year()%100),
			"{{POSTED_SEQ}}", strconv.FormatInt(seq, 10),
		).Replace(fmtStr)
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
		vars      string
		pre       formula.Decimal
		remarks   string
		taxIDs    []int64
	}
	rows, err := tx.Query(ctx, `
		SELECT id, product_id, product_name, product_remarks, hsn_code, variable_types, sales_price_formula, rate, quantity, variable_values, pre_tax_amount, COALESCE(remarks, '')
		FROM finance_invoices.draft_invoice_lines WHERE draft_invoice_id = $1 ORDER BY id`, draftID)
	if err != nil {
		return 0, err
	}
	var dLines []dLine
	for rows.Next() {
		var dl dLine
		if err := rows.Scan(&dl.id, &dl.prodID, &dl.prodName, &dl.prodRem, &dl.hsn, &dl.varTypes, &dl.spFormula, &dl.rate, &dl.qty, &dl.vars, &dl.pre, &dl.remarks); err != nil {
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
			created_at, updated_at, posted_at, number, reference, eway_bill_number, payment_reference, bank_account, remarks,
			journal_id, datetime, delivery_date, customer_id, journal_entry_id
		) VALUES (now(), now(), now(), $1, NULLIF($2, ''), NULLIF($3, ''), NULLIF($4, ''), NULLIF($5, ''), NULLIF($6, ''), $7, $8, $9, $10, $11)
		RETURNING id`,
		num, ref, eway, payRef, bankAcct, remarks, journalID, dt, delDate, custID, jeID,
	).Scan(&postedID); err != nil {
		return 0, err
	}
	firstItemID := itemIDs[0]
	for _, dl := range dLines {
		var pLineID int64
		if err := tx.QueryRow(ctx, `
			INSERT INTO finance_invoices.posted_invoice_lines (
				created_at, updated_at, posted_invoice_id, product_id, product_name, product_remarks, hsn_code,
				variable_types, sales_price_formula, rate, quantity, variable_values, pre_tax_amount, remarks, journal_entry_item_id
			) VALUES (now(), now(), $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, NULLIF($12, ''), $13) RETURNING id`,
			postedID, dl.prodID, dl.prodName, dl.prodRem, dl.hsn, dl.varTypes, dl.spFormula,
			dl.rate.NumericValue(), dl.qty.NumericValue(), dl.vars, dl.pre.NumericValue(), dl.remarks, firstItemID,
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
	var num, ref, eway, payRef, bankAcct, remarks string
	err = tx.QueryRow(ctx, `
		SELECT posted_at, number, COALESCE(reference, ''), COALESCE(eway_bill_number, ''), COALESCE(payment_reference, ''),
		       COALESCE(bank_account, ''), COALESCE(remarks, ''), journal_id, datetime, delivery_date, customer_id, journal_entry_id
		FROM finance_invoices.posted_invoices WHERE id = $1 FOR UPDATE`, postedID).
		Scan(&postedAt, &num, &ref, &eway, &payRef, &bankAcct, &remarks, &jid, &dt, &delDate, &custID, &jeID)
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
			created_at, updated_at, posted_invoice_id, posted_at, cancelled_at, number, reference, eway_bill_number, payment_reference, bank_account, remarks,
			credit_note_id, journal_id, datetime, delivery_date, customer_id
		) VALUES (now(), now(), $1, $2, now(), $3, NULLIF($4, ''), NULLIF($5, ''), NULLIF($6, ''), NULLIF($7, ''), NULLIF($8, ''), $9, $10, $11, $12, $13)
		RETURNING id`,
		postedID, postedAt, num, ref, eway, payRef, bankAcct, remarks, cnID, jid, dt, delDate, custID,
	).Scan(&cancelledID); err != nil {
		return 0, err
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO finance_invoices.cancelled_invoice_lines (
			created_at, updated_at, cancelled_invoice_id, product_id, product_name, product_remarks, hsn_code,
			variable_types, sales_price_formula, rate, quantity, variable_values, pre_tax_amount, remarks, journal_entry_item_id
		)
		SELECT now(), now(), $1, product_id, product_name, product_remarks, hsn_code,
		       variable_types, sales_price_formula, rate, quantity, variable_values, pre_tax_amount, remarks, journal_entry_item_id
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
	var num, ref, eway, payRef, bankAcct, remarks string
	err = tx.QueryRow(ctx, `
		SELECT number, COALESCE(reference, ''), COALESCE(eway_bill_number, ''), COALESCE(payment_reference, ''),
		       COALESCE(bank_account, ''), COALESCE(remarks, ''), datetime, delivery_date, customer_id, journal_entry_id
		FROM finance_invoices.posted_invoices WHERE id = $1 FOR UPDATE`, postedID).
		Scan(&num, &ref, &eway, &payRef, &bankAcct, &remarks, &dt, &delDate, &custID, &jeID)
	if err != nil {
		return 0, err
	}
	var draftID int64
	if err := tx.QueryRow(ctx, `
		INSERT INTO finance_invoices.draft_invoices (
			created_at, updated_at, number, reference, eway_bill_number, payment_reference, bank_account, remarks, datetime, delivery_date, customer_id
		) VALUES (now(), now(), $1, NULLIF($2, ''), NULLIF($3, ''), NULLIF($4, ''), NULLIF($5, ''), NULLIF($6, ''), $7, $8, $9)
		RETURNING id`, num, ref, eway, payRef, bankAcct, remarks, dt, delDate, custID).Scan(&draftID); err != nil {
		return 0, err
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO finance_invoices.draft_invoice_lines (
			created_at, updated_at, draft_invoice_id, product_id, product_name, product_remarks, hsn_code,
			variable_types, sales_price_formula, rate, quantity, variable_values, pre_tax_amount, remarks
		)
		SELECT now(), now(), $1, product_id, product_name, product_remarks, hsn_code,
		       variable_types, sales_price_formula, rate, quantity, variable_values, pre_tax_amount, remarks
		FROM finance_invoices.posted_invoice_lines WHERE posted_invoice_id = $2`, draftID, postedID); err != nil {
		return 0, err
	}
	if err := runTransitionHooks(ctx, app, tx, KindPosted, postedID, KindDraft, draftID); err != nil {
		return 0, err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM finance_invoices.posted_invoices WHERE id = $1`, postedID); err != nil {
		return 0, err
	}
	if delJE, ok := app.GetItem[financeaccounts.DeleteMutableJournalEntryFunc]("finance_accounts", "services", "delete_mutable_journal_entry"); ok && delJE != nil {
		_ = delJE(ctx, jeID)
	}
	return draftID, tx.Commit(ctx)
}

func payPostedInvoice(ctx context.Context, app *core.App, pool *pgxpool.Pool, postedID int64, amount formula.Decimal, dt time.Time) (int64, error) {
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
	if err := tx.QueryRow(ctx, `SELECT customer_id FROM finance_invoices.posted_invoices WHERE id = $1 FOR UPDATE`, postedID).Scan(&custID); err != nil {
		return 0, err
	}
	var paidAlready bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM finance_invoices.paid_invoices WHERE posted_invoice_id = $1)`, postedID).Scan(&paidAlready); err != nil {
		return 0, err
	}
	if paidAlready {
		return 0, errors.New("invoice is already fully paid")
	}
	var invoiceTotal formula.Decimal
	if err := tx.QueryRow(ctx, `SELECT COALESCE(SUM(pre_tax_amount), 0) FROM finance_invoices.posted_invoice_lines WHERE posted_invoice_id = $1`, postedID).Scan(&invoiceTotal); err != nil {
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
		CustomerID: custID,
		Amount:     amount,
		Datetime:   dt,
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
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	var sqlStr string
	switch tab {
	case "quotations":
		sqlStr = `SELECT q.id, 'quotations', COALESCE(q.number, '#' || q.id::text), q.customer_id, q.datetime, COALESCE(SUM(l.pre_tax_amount), 0)
			FROM finance_invoices.quotation_invoices q
			LEFT JOIN finance_invoices.quotation_invoice_lines l ON l.quotation_invoice_id = q.id
			WHERE ($1 = '' OR lower(COALESCE(q.number, '')) LIKE '%' || lower($1) || '%')
			GROUP BY q.id ORDER BY q.id DESC LIMIT $2`
	case "posted":
		sqlStr = `SELECT p.id, 'posted', p.number, p.customer_id, p.datetime, COALESCE(SUM(l.pre_tax_amount), 0)
			FROM finance_invoices.posted_invoices p
			LEFT JOIN finance_invoices.posted_invoice_lines l ON l.posted_invoice_id = p.id
			WHERE NOT EXISTS (SELECT 1 FROM finance_invoices.cancelled_invoices c WHERE c.posted_invoice_id = p.id)
			  AND ($1 = '' OR lower(p.number) LIKE '%' || lower($1) || '%')
			GROUP BY p.id ORDER BY p.id DESC LIMIT $2`
	case "cancelled":
		sqlStr = `SELECT c.id, 'cancelled', c.number, c.customer_id, c.datetime, COALESCE(SUM(l.pre_tax_amount), 0)
			FROM finance_invoices.cancelled_invoices c
			LEFT JOIN finance_invoices.cancelled_invoice_lines l ON l.cancelled_invoice_id = c.id
			WHERE ($1 = '' OR lower(c.number) LIKE '%' || lower($1) || '%')
			GROUP BY c.id ORDER BY c.id DESC LIMIT $2`
	default:
		sqlStr = `SELECT d.id, 'drafts', COALESCE(d.number, '#' || d.id::text), d.customer_id, d.datetime, COALESCE(SUM(l.pre_tax_amount), 0)
			FROM finance_invoices.draft_invoices d
			LEFT JOIN finance_invoices.draft_invoice_lines l ON l.draft_invoice_id = d.id
			WHERE ($1 = '' OR lower(COALESCE(d.number, '')) LIKE '%' || lower($1) || '%')
			GROUP BY d.id ORDER BY d.id DESC LIMIT $2`
	}
	rows, err := pool.Query(ctx, sqlStr, strings.TrimSpace(query), limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []InvoiceSummary
	for rows.Next() {
		var s InvoiceSummary
		if err := rows.Scan(&s.ID, &s.Kind, &s.Number, &s.CustomerID, &s.Datetime, &s.Total); err != nil {
			return nil, err
		}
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
