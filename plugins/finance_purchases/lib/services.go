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
	financeproducts "github.com/lariv-in/lariv/plugins/finance_products/lib"
	financetaxes "github.com/lariv-in/lariv/plugins/finance_taxes/lib"
	formula "github.com/lariv-in/lariv/plugins/lariv_formula/lib"
)

func installServices(app *core.App) {
	app.SetItem(CreateDraftPurchaseFunc(func(ctx context.Context, in DraftPurchaseInput) (int64, error) {
		pool, err := poolFromBus(app)
		if err != nil {
			return 0, err
		}
		return createDraftPurchase(ctx, app, pool, in)
	}), busNamespace, "services", "create_draft")

	app.SetItem(UpdateDraftPurchaseFunc(func(ctx context.Context, id int64, in DraftPurchaseInput) error {
		pool, err := poolFromBus(app)
		if err != nil {
			return err
		}
		return updateDraftPurchase(ctx, app, pool, id, in)
	}), busNamespace, "services", "update_draft")

	app.SetItem(DeleteDraftPurchaseFunc(func(ctx context.Context, id int64) error {
		pool, err := poolFromBus(app)
		if err != nil {
			return err
		}
		return deleteDraftPurchase(ctx, pool, id)
	}), busNamespace, "services", "delete_draft")

	app.SetItem(SearchPurchasesFunc(func(ctx context.Context, tab, query string, limit int) ([]PurchaseSummary, error) {
		pool, err := poolFromBus(app)
		if err != nil {
			return nil, err
		}
		return searchPurchases(ctx, pool, tab, query, limit)
	}), busNamespace, "services", "search_purchases")
}

func createDraftPurchase(ctx context.Context, app *core.App, pool *pgxpool.Pool, in DraftPurchaseInput) (int64, error) {
	if in.VendorID <= 0 {
		return 0, errors.New("vendor is required")
	}
	if len(in.Lines) == 0 {
		return 0, errors.New("at least one purchase line is required")
	}
	priceFn, _ := app.GetItem[financeproducts.PriceLineFunc]("finance_products", "services", "price_line")

	tx, err := pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var id int64
	err = tx.QueryRow(ctx, `
		INSERT INTO finance_purchases.draft_purchases (
			created_at, updated_at, number, reference, payment_reference, bank_account, remarks, datetime, delivery_date, vendor_id
		) VALUES (now(), now(), NULLIF($1, ''), NULLIF($2, ''), NULLIF($3, ''), NULLIF($4, ''), NULLIF($5, ''), $6, $7, $8)
		RETURNING id`,
		strings.TrimSpace(in.Number), strings.TrimSpace(in.Reference), strings.TrimSpace(in.PaymentReference),
		strings.TrimSpace(in.BankAccount), strings.TrimSpace(in.Remarks), in.Datetime, in.DeliveryDate, in.VendorID,
	).Scan(&id)
	if err != nil {
		return 0, err
	}
	if err := insertDraftLinesAndTaxes(ctx, tx, id, in, priceFn); err != nil {
		return 0, err
	}
	return id, tx.Commit(ctx)
}

func updateDraftPurchase(ctx context.Context, app *core.App, pool *pgxpool.Pool, id int64, in DraftPurchaseInput) error {
	if in.VendorID <= 0 {
		return errors.New("vendor is required")
	}
	if len(in.Lines) == 0 {
		return errors.New("at least one purchase line is required")
	}
	priceFn, _ := app.GetItem[financeproducts.PriceLineFunc]("finance_products", "services", "price_line")

	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var posted bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM finance_purchases.posted_purchases WHERE draft_purchase_id = $1)`, id).Scan(&posted); err != nil {
		return err
	}
	if posted {
		return errors.New("cannot edit an already-posted purchase")
	}
	tag, err := tx.Exec(ctx, `
		UPDATE finance_purchases.draft_purchases
		SET updated_at = now(), number = NULLIF($1, ''), reference = NULLIF($2, ''), payment_reference = NULLIF($3, ''),
		    bank_account = NULLIF($4, ''), remarks = NULLIF($5, ''), datetime = $6, delivery_date = $7, vendor_id = $8
		WHERE id = $9`,
		strings.TrimSpace(in.Number), strings.TrimSpace(in.Reference), strings.TrimSpace(in.PaymentReference),
		strings.TrimSpace(in.BankAccount), strings.TrimSpace(in.Remarks), in.Datetime, in.DeliveryDate, in.VendorID, id,
	)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return pgx.ErrNoRows
	}
	if _, err := tx.Exec(ctx, `DELETE FROM finance_purchases.draft_purchase_taxes WHERE draft_purchase_id = $1`, id); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM finance_purchases.draft_purchase_lines WHERE draft_purchase_id = $1`, id); err != nil {
		return err
	}
	if err := insertDraftLinesAndTaxes(ctx, tx, id, in, priceFn); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func insertDraftLinesAndTaxes(ctx context.Context, tx pgx.Tx, draftID int64, in DraftPurchaseInput, priceFn financeproducts.PriceLineFunc) error {
	for _, tid := range in.TaxIDs {
		if _, err := tx.Exec(ctx, `INSERT INTO finance_purchases.draft_purchase_taxes (draft_purchase_id, tax_id) VALUES ($1, $2) ON CONFLICT DO NOTHING`, draftID, tid); err != nil {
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
		if err := tx.QueryRow(ctx, `
			INSERT INTO finance_purchases.draft_purchase_lines (
				created_at, updated_at, draft_purchase_id, product_id, rate, quantity, variable_values, pre_tax_amount, remarks
			) VALUES (now(), now(), $1, $2, $3, $4, $5, $6, NULLIF($7, '')) RETURNING id`,
			draftID, l.ProductID, unitRate.NumericValue(), l.Quantity.NumericValue(), vars, preTax.NumericValue(), strings.TrimSpace(l.Remarks),
		).Scan(&lineID); err != nil {
			return err
		}
		for _, tid := range l.TaxIDs {
			if _, err := tx.Exec(ctx, `INSERT INTO finance_purchases.draft_purchase_line_taxes (draft_purchase_line_id, tax_id) VALUES ($1, $2) ON CONFLICT DO NOTHING`, lineID, tid); err != nil {
				return err
			}
		}
	}
	return nil
}

func deleteDraftPurchase(ctx context.Context, pool *pgxpool.Pool, id int64) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var posted bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM finance_purchases.posted_purchases WHERE draft_purchase_id = $1)`, id).Scan(&posted); err != nil {
		return err
	}
	if posted {
		return errors.New("cannot delete an already-posted purchase")
	}
	tag, err := tx.Exec(ctx, `DELETE FROM finance_purchases.draft_purchases WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return pgx.ErrNoRows
	}
	return tx.Commit(ctx)
}

func postDraftPurchase(ctx context.Context, app *core.App, pool *pgxpool.Pool, draftID int64) (int64, error) {
	evalProd, ok := app.GetItem[financeproducts.EvaluateProductTemplateFunc]("finance_products", "services", "evaluate_template_lines")
	if !ok || evalProd == nil {
		return 0, errors.New("finance_products.services.evaluate_template_lines not available")
	}
	evalTax, ok := app.GetItem[financetaxes.EvaluateTaxFunc]("finance_taxes", "services", "evaluate_tax")
	if !ok || evalTax == nil {
		return 0, errors.New("finance_taxes.services.evaluate_tax not available")
	}
	createSD, ok := app.GetItem[financeaccounts.CreateSourceDocFunc]("finance_accounts", "services", "create_source_doc")
	if !ok || createSD == nil {
		return 0, errors.New("finance_accounts.services.create_source_doc not available")
	}
	insertJE, ok := app.GetItem[financeaccounts.InsertJournalEntryFunc]("finance_accounts", "services", "insert_journal_entry")
	if !ok || insertJE == nil {
		return 0, errors.New("finance_accounts.services.insert_journal_entry not available")
	}
	updateSD, ok := app.GetItem[financeaccounts.UpdateSourceDocIDFunc]("finance_accounts", "services", "update_source_doc_id")
	if !ok || updateSD == nil {
		return 0, errors.New("finance_accounts.services.update_source_doc_id not available")
	}

	tx, err := pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var dt time.Time
	var delDate *time.Time
	var vendorID int64
	var num, ref, payRef, bankAcct, remarks string
	err = tx.QueryRow(ctx, `
		SELECT datetime, delivery_date, vendor_id, COALESCE(number, ''), COALESCE(reference, ''), COALESCE(payment_reference, ''), COALESCE(bank_account, ''), COALESCE(remarks, '')
		FROM finance_purchases.draft_purchases WHERE id = $1 FOR UPDATE`, draftID).
		Scan(&dt, &delDate, &vendorID, &num, &ref, &payRef, &bankAcct, &remarks)
	if err != nil {
		return 0, err
	}

	var already bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM finance_purchases.posted_purchases WHERE draft_purchase_id = $1)`, draftID).Scan(&already); err != nil {
		return 0, err
	}
	if already {
		return 0, errors.New("draft purchase is already posted")
	}

	if num == "" {
		var fmtStr string
		_ = tx.QueryRow(ctx, `SELECT COALESCE(NULLIF(purchase_number_format, ''), $1) FROM finance_purchases.purchase_preferences WHERE id = 1`, defaultPurchaseNumFmt).Scan(&fmtStr)
		if fmtStr == "" {
			fmtStr = defaultPurchaseNumFmt
		}
		var seq int64
		if err := tx.QueryRow(ctx, `SELECT nextval('finance_purchases.purchase_number_seq')`).Scan(&seq); err != nil {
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

	// Load draft lines.
	type dLine struct {
		id, prodID     int64
		prodName, vars string
		rate, qty, pre formula.Decimal
		remarks        string
		taxIDs         []int64
	}
	rows, err := tx.Query(ctx, `
		SELECT l.id, l.product_id, p.name, l.rate, l.quantity, l.variable_values, l.pre_tax_amount, COALESCE(l.remarks, '')
		FROM finance_purchases.draft_purchase_lines l
		JOIN finance_products.products p ON p.id = l.product_id
		WHERE l.draft_purchase_id = $1 ORDER BY l.id`, draftID)
	if err != nil {
		return 0, err
	}
	var dLines []dLine
	for rows.Next() {
		var dl dLine
		if err := rows.Scan(&dl.id, &dl.prodID, &dl.prodName, &dl.rate, &dl.qty, &dl.vars, &dl.pre, &dl.remarks); err != nil {
			rows.Close()
			return 0, err
		}
		dLines = append(dLines, dl)
	}
	rows.Close()
	if len(dLines) == 0 {
		return 0, errors.New("cannot post a purchase with no lines")
	}

	var journalID int64
	var jeLines []financeaccounts.JournalLineSpec
	// Note: each line's GL lines are negated relative to sales if desired, or evaluated directly from product template.
	for i := range dLines {
		dl := &dLines[i]
		tRows, err := tx.Query(ctx, `SELECT tax_id FROM finance_purchases.draft_purchase_line_taxes WHERE draft_purchase_line_id = $1`, dl.id)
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

		jid, pEval, err := evalProd(ctx, dl.prodID, dl.qty, dl.rate, dl.pre, dl.vars)
		if err != nil {
			return 0, err
		}
		if journalID == 0 {
			journalID = jid
		}
		for _, el := range pEval {
			jeLines = append(jeLines, financeaccounts.JournalLineSpec{AccountID: el.AccountID, Amount: el.Amount})
		}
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

	sdID, err := createSD(ctx, tx, PostedPurchaseSourceDocType, 0)
	if err != nil {
		return 0, err
	}
	jeID, itemIDs, err := insertJE(ctx, tx, dt, sdID, journalID, jeLines)
	if err != nil {
		return 0, err
	}

	var postedID int64
	if err := tx.QueryRow(ctx, `
		INSERT INTO finance_purchases.posted_purchases (
			created_at, updated_at, draft_purchase_id, posted_at, number, reference, payment_reference, bank_account, remarks,
			journal_id, datetime, delivery_date, vendor_id, journal_entry_id
		) VALUES (now(), now(), $1, now(), $2, NULLIF($3, ''), NULLIF($4, ''), NULLIF($5, ''), NULLIF($6, ''), $7, $8, $9, $10, $11)
		RETURNING id`,
		draftID, num, ref, payRef, bankAcct, remarks, journalID, dt, delDate, vendorID, jeID,
	).Scan(&postedID); err != nil {
		return 0, err
	}
	firstItemID := itemIDs[0]
	for _, dl := range dLines {
		var pLineID int64
		if err := tx.QueryRow(ctx, `
			INSERT INTO finance_purchases.posted_purchase_lines (
				created_at, updated_at, posted_purchase_id, product_id, product_name, rate, quantity, variable_values, pre_tax_amount, remarks, journal_entry_item_id
			) VALUES (now(), now(), $1, $2, $3, $4, $5, $6, $7, NULLIF($8, ''), $9) RETURNING id`,
			postedID, dl.prodID, dl.prodName, dl.rate.NumericValue(), dl.qty.NumericValue(), dl.vars, dl.pre.NumericValue(), dl.remarks, firstItemID,
		).Scan(&pLineID); err != nil {
			return 0, err
		}
		for _, tid := range dl.taxIDs {
			if _, err := tx.Exec(ctx, `INSERT INTO finance_purchases.posted_purchase_line_taxes (posted_purchase_line_id, tax_id) VALUES ($1, $2) ON CONFLICT DO NOTHING`, pLineID, tid); err != nil {
				return 0, err
			}
		}
	}
	if err := updateSD(ctx, tx, sdID, postedID); err != nil {
		return 0, err
	}
	return postedID, tx.Commit(ctx)
}

func cancelPostedPurchase(ctx context.Context, app *core.App, pool *pgxpool.Pool, postedID int64, reason string) (int64, error) {
	createSD, _ := app.GetItem[financeaccounts.CreateSourceDocFunc]("finance_accounts", "services", "create_source_doc")
	revJE, _ := app.GetItem[financeaccounts.CreateReversingJournalEntryFunc]("finance_accounts", "services", "create_reversing_journal_entry")
	updateSD, _ := app.GetItem[financeaccounts.UpdateSourceDocIDFunc]("finance_accounts", "services", "update_source_doc_id")

	tx, err := pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var postedAt *time.Time
	var dt time.Time
	var delDate *time.Time
	var jid, vendorID, jeID int64
	var num, ref, payRef, bankAcct, remarks string
	err = tx.QueryRow(ctx, `
		SELECT posted_at, number, COALESCE(reference, ''), COALESCE(payment_reference, ''), COALESCE(bank_account, ''), COALESCE(remarks, ''),
		       journal_id, datetime, delivery_date, vendor_id, journal_entry_id
		FROM finance_purchases.posted_purchases WHERE id = $1 FOR UPDATE`, postedID).
		Scan(&postedAt, &num, &ref, &payRef, &bankAcct, &remarks, &jid, &dt, &delDate, &vendorID, &jeID)
	if err != nil {
		return 0, err
	}

	sdID, err := createSD(ctx, tx, PurchaseReversalSourceDocType, 0)
	if err != nil {
		return 0, err
	}
	revID, err := revJE(ctx, tx, time.Now().UTC(), sdID, jeID, nil)
	if err != nil {
		return 0, err
	}
	var cancelledID int64
	if err := tx.QueryRow(ctx, `
		INSERT INTO finance_purchases.cancelled_purchases (
			created_at, updated_at, posted_purchase_id, posted_at, cancelled_at, number, reference, payment_reference, bank_account, remarks,
			journal_id, datetime, delivery_date, vendor_id, reversed_journal_entry_id, reason
		) VALUES (now(), now(), $1, $2, now(), $3, NULLIF($4, ''), NULLIF($5, ''), NULLIF($6, ''), NULLIF($7, ''), $8, $9, $10, $11, $12, NULLIF($13, ''))
		RETURNING id`,
		postedID, postedAt, num, ref, payRef, bankAcct, remarks, jid, dt, delDate, vendorID, revID, strings.TrimSpace(reason),
	).Scan(&cancelledID); err != nil {
		return 0, err
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO finance_purchases.cancelled_purchase_lines (
			created_at, updated_at, cancelled_purchase_id, product_id, product_name, rate, quantity, variable_values, pre_tax_amount, remarks, journal_entry_item_id
		)
		SELECT now(), now(), $1, product_id, product_name, rate, quantity, variable_values, pre_tax_amount, remarks, journal_entry_item_id
		FROM finance_purchases.posted_purchase_lines WHERE posted_purchase_id = $2`, cancelledID, postedID); err != nil {
		return 0, err
	}
	if err := updateSD(ctx, tx, sdID, cancelledID); err != nil {
		return 0, err
	}
	return cancelledID, tx.Commit(ctx)
}

func searchPurchases(ctx context.Context, pool *pgxpool.Pool, tab, query string, limit int) ([]PurchaseSummary, error) {
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	var sqlStr string
	switch tab {
	case "posted":
		sqlStr = `SELECT p.id, 'posted', p.number, p.vendor_id, p.datetime, COALESCE(SUM(l.pre_tax_amount), 0)
			FROM finance_purchases.posted_purchases p
			LEFT JOIN finance_purchases.posted_purchase_lines l ON l.posted_purchase_id = p.id
			WHERE NOT EXISTS (SELECT 1 FROM finance_purchases.cancelled_purchases c WHERE c.posted_purchase_id = p.id)
			  AND ($1 = '' OR lower(p.number) LIKE '%' || lower($1) || '%')
			GROUP BY p.id ORDER BY p.id DESC LIMIT $2`
	case "cancelled":
		sqlStr = `SELECT c.id, 'cancelled', c.number, c.vendor_id, c.datetime, COALESCE(SUM(l.pre_tax_amount), 0)
			FROM finance_purchases.cancelled_purchases c
			LEFT JOIN finance_purchases.cancelled_purchase_lines l ON l.cancelled_purchase_id = c.id
			WHERE ($1 = '' OR lower(c.number) LIKE '%' || lower($1) || '%')
			GROUP BY c.id ORDER BY c.id DESC LIMIT $2`
	default:
		sqlStr = `SELECT d.id, 'draft', COALESCE(d.number, '#' || d.id::text), d.vendor_id, d.datetime, COALESCE(SUM(l.pre_tax_amount), 0)
			FROM finance_purchases.draft_purchases d
			LEFT JOIN finance_purchases.draft_purchase_lines l ON l.draft_purchase_id = d.id
			WHERE NOT EXISTS (SELECT 1 FROM finance_purchases.posted_purchases p WHERE p.draft_purchase_id = d.id)
			  AND ($1 = '' OR lower(COALESCE(d.number, '')) LIKE '%' || lower($1) || '%')
			GROUP BY d.id ORDER BY d.id DESC LIMIT $2`
	}
	rows, err := pool.Query(ctx, sqlStr, strings.TrimSpace(query), limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []PurchaseSummary
	for rows.Next() {
		var s PurchaseSummary
		if err := rows.Scan(&s.ID, &s.Kind, &s.Number, &s.VendorID, &s.Datetime, &s.Total); err != nil {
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
