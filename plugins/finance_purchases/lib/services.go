package lib

import (
	"context"
	"errors"
	"fmt"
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
	pgdb "github.com/lariv-in/lariv/plugins/pgdb/lib"
	party "github.com/lariv-in/lariv/plugins/transacting_party/lib"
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

func requireTransactingParty(ctx context.Context, app *core.App, id int64) error {
	fn, ok := app.GetItem[party.RequireExistingTransactingPartyFunc]("transacting_party", "services", "require_existing")
	if !ok || fn == nil {
		return errors.New("transacting_party.services.require_existing not available")
	}
	_, err := fn(ctx, id)
	return err
}

// generateInternalPurchaseNumber formats the next value of purchase_number_seq using
// purchase_preferences.purchase_number_format (or defaultPurchaseNumFmt if unset).
func generateInternalPurchaseNumber(ctx context.Context, tx pgx.Tx, dt time.Time) (string, error) {
	var fmtStr string
	_ = tx.QueryRow(ctx, `SELECT COALESCE(NULLIF(purchase_number_format, ''), $1) FROM finance_purchases.purchase_preferences WHERE id = 1`, defaultPurchaseNumFmt).Scan(&fmtStr)
	if fmtStr == "" {
		fmtStr = defaultPurchaseNumFmt
	}
	var seq int64
	if err := tx.QueryRow(ctx, `SELECT nextval('finance_purchases.purchase_number_seq')`).Scan(&seq); err != nil {
		return "", err
	}
	return financecommon.RenderNumberTemplate(fmtStr, financecommon.NewNumberTemplateData(seq, dt, "PUR"))
}

func createDraftPurchase(ctx context.Context, app *core.App, pool *pgxpool.Pool, in DraftPurchaseInput) (int64, error) {
	if in.TransactingPartyID <= 0 {
		return 0, errors.New("transacting party is required")
	}
	if err := requireTransactingParty(ctx, app, in.TransactingPartyID); err != nil {
		return 0, err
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

	internalNum := strings.TrimSpace(in.InternalNumber)
	if internalNum == "" {
		internalNum, err = generateInternalPurchaseNumber(ctx, tx, in.Datetime)
		if err != nil {
			return 0, err
		}
	}

	var id int64
	err = tx.QueryRow(ctx, `
		INSERT INTO finance_purchases.draft_purchases (
			created_at, updated_at, internal_number, number, "references", payment_reference, bank_account_id, vnode_id, remarks, datetime, delivery_date, transacting_party_id
		) VALUES (now(), now(), $1, NULLIF($2, ''), $3, NULLIF($4, ''), $5, $6, NULLIF($7, ''), $8, $9, $10)
		RETURNING id`,
		internalNum, strings.TrimSpace(in.Number), financecommon.NormalizeReferences(in.References), strings.TrimSpace(in.PaymentReference),
		in.BankAccountID, in.VNodeID, strings.TrimSpace(in.Remarks), in.Datetime, in.DeliveryDate, in.TransactingPartyID,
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
	if in.TransactingPartyID <= 0 {
		return errors.New("transacting party is required")
	}
	if err := requireTransactingParty(ctx, app, in.TransactingPartyID); err != nil {
		return err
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
		SET updated_at = now(), internal_number = COALESCE(NULLIF($1, ''), internal_number), number = NULLIF($2, ''), "references" = $3, payment_reference = NULLIF($4, ''),
		    bank_account_id = $5, vnode_id = $6, remarks = NULLIF($7, ''), datetime = $8, delivery_date = $9, transacting_party_id = $10
		WHERE id = $11`,
		strings.TrimSpace(in.InternalNumber), strings.TrimSpace(in.Number), financecommon.NormalizeReferences(in.References), strings.TrimSpace(in.PaymentReference),
		in.BankAccountID, in.VNodeID, strings.TrimSpace(in.Remarks), in.Datetime, in.DeliveryDate, in.TransactingPartyID, id,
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

// insertDraftLinesAndTaxes validates each line, resolves catalog product names and
// optional price_line overrides, and inserts draft purchase lines and tax join rows.
func insertDraftLinesAndTaxes(ctx context.Context, tx pgx.Tx, draftID int64, in DraftPurchaseInput, priceFn financeproducts.PriceLineFunc) error {
	for _, tid := range in.TaxIDs {
		if _, err := tx.Exec(ctx, `INSERT INTO finance_purchases.draft_purchase_taxes (draft_purchase_id, tax_id) VALUES ($1, $2) ON CONFLICT DO NOTHING`, draftID, tid); err != nil {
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
			var catalogName string
			if err := tx.QueryRow(ctx, `SELECT name FROM finance_products.products WHERE id = $1`, id).Scan(&catalogName); err != nil {
				if errors.Is(err, pgx.ErrNoRows) {
					return fmt.Errorf("product %d not found", id)
				}
				return err
			}
			if prodName == "" {
				prodName = catalogName
			}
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
		if l.HSNCode != nil && *l.HSNCode <= 0 {
			return errors.New("line HSN/SAC code must be a positive integer")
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
		if err := tx.QueryRow(ctx, `
			INSERT INTO finance_purchases.draft_purchase_lines (
				created_at, updated_at, draft_purchase_id, product_id, product_name, hsn_code, rate, quantity, variable_values, pre_tax_amount, remarks
			) VALUES (now(), now(), $1, $2, $3, $4, $5, $6, $7, $8, NULLIF($9, '')) RETURNING id`,
			draftID, productID, prodName, l.HSNCode, unitRate.NumericValue(), l.Quantity.NumericValue(), vars, preTax.NumericValue(), strings.TrimSpace(l.Remarks),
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

type postJEOverride struct {
	JournalID int64
	Datetime  time.Time
	Lines     []financeaccounts.JournalLineSpec
}

func previewDraftPurchasePost(ctx context.Context, app *core.App, pool *pgxpool.Pool, draftID int64) (int64, string, time.Time, string, error) {
	evalProd, _ := app.GetItem[financeproducts.EvaluateProductTemplateFunc]("finance_products", "services", "evaluate_template_lines")
	evalTax, _ := app.GetItem[financetaxes.EvaluateTaxFunc]("finance_taxes", "services", "evaluate_tax")

	var dt time.Time
	if err := pool.QueryRow(ctx, `SELECT datetime FROM finance_purchases.draft_purchases WHERE id = $1`, draftID).Scan(&dt); err != nil {
		return 0, "", time.Time{}, "[]", err
	}
	rows, err := pool.Query(ctx, `
		SELECT id, product_id, rate, quantity, variable_values, pre_tax_amount
		FROM finance_purchases.draft_purchase_lines WHERE draft_purchase_id = $1 ORDER BY id`, draftID)
	if err != nil {
		return 0, "", dt, "[]", err
	}
	type previewLine struct {
		id             int64
		prodID         *int64
		rate, qty, pre formula.Decimal
		vars           string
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
		if evalProd != nil && dl.prodID != nil {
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
			tRows, err := pool.Query(ctx, `SELECT tax_id FROM finance_purchases.draft_purchase_line_taxes WHERE draft_purchase_line_id = $1`, dl.id)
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

func postDraftPurchase(ctx context.Context, app *core.App, pool *pgxpool.Pool, draftID int64) (int64, error) {
	return postDraftPurchaseWithJE(ctx, app, pool, draftID, nil)
}

// postDraftPurchaseWithJE locks the draft purchase row, copies its lines and taxes to
// posted_purchases, creates a finance_accounts source doc and balanced journal entry
// (using override when supplied), and updates the source doc's ID in one transaction.
func postDraftPurchaseWithJE(ctx context.Context, app *core.App, pool *pgxpool.Pool, draftID int64, override *postJEOverride) (int64, error) {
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
	var internalNum, num, payRef, remarks string
	var refs [][2]string
	var bankAcctID, vnodeID, jobID *int64
	err = tx.QueryRow(ctx, `
		SELECT datetime, delivery_date, transacting_party_id, internal_number, COALESCE(number, ''), COALESCE("references", '[]'::jsonb), COALESCE(payment_reference, ''), bank_account_id, vnode_id, COALESCE(remarks, ''), job_id
		FROM finance_purchases.draft_purchases WHERE id = $1 FOR UPDATE`, draftID).
		Scan(&dt, &delDate, &vendorID, &internalNum, &num, &refs, &payRef, &bankAcctID, &vnodeID, &remarks, &jobID)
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

	if strings.TrimSpace(num) == "" {
		return 0, errors.New("purchase number is required before posting")
	}

	// Load draft lines.
	type dLine struct {
		id        int64
		prodID    *int64
		prodName  string
		hsn       *int64
		vars      string
		rate, qty formula.Decimal
		pre       formula.Decimal
		remarks   string
		taxIDs    []int64
	}
	rows, err := tx.Query(ctx, `
		SELECT l.id, l.product_id, l.product_name, l.hsn_code, l.rate, l.quantity, l.variable_values, l.pre_tax_amount, COALESCE(l.remarks, '')
		FROM finance_purchases.draft_purchase_lines l
		WHERE l.draft_purchase_id = $1 ORDER BY l.id`, draftID)
	if err != nil {
		return 0, err
	}
	var dLines []dLine
	for rows.Next() {
		var dl dLine
		if err := rows.Scan(&dl.id, &dl.prodID, &dl.prodName, &dl.hsn, &dl.rate, &dl.qty, &dl.vars, &dl.pre, &dl.remarks); err != nil {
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

		if dl.prodID != nil {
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

	if override != nil {
		journalID = override.JournalID
		dt = override.Datetime
		jeLines = override.Lines
	}
	if journalID <= 0 {
		return 0, errors.New("choose a journal for the entry; no product supplies one")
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
			created_at, updated_at, draft_purchase_id, posted_at, internal_number, number, "references", payment_reference, bank_account_id, vnode_id, remarks,
			journal_id, datetime, delivery_date, transacting_party_id, journal_entry_id, job_id
		) VALUES (now(), now(), $1, now(), $2, $3, $4, NULLIF($5, ''), $6, $7, NULLIF($8, ''), $9, $10, $11, $12, $13, $14)
		RETURNING id`,
		draftID, internalNum, num, financecommon.NormalizeReferences(refs), payRef, bankAcctID, vnodeID, remarks, journalID, dt, delDate, vendorID, jeID, jobID,
	).Scan(&postedID); err != nil {
		return 0, err
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO finance_purchases.posted_purchase_taxes (posted_purchase_id, tax_id)
		SELECT $1, tax_id FROM finance_purchases.draft_purchase_taxes WHERE draft_purchase_id = $2
		ON CONFLICT DO NOTHING`, postedID, draftID); err != nil {
		return 0, err
	}
	firstItemID := itemIDs[0]
	for _, dl := range dLines {
		var pLineID int64
		if err := tx.QueryRow(ctx, `
			INSERT INTO finance_purchases.posted_purchase_lines (
				created_at, updated_at, posted_purchase_id, product_id, product_name, hsn_code, rate, quantity, variable_values, pre_tax_amount, remarks, journal_entry_item_id
			) VALUES (now(), now(), $1, $2, $3, $4, $5, $6, $7, $8, NULLIF($9, ''), $10) RETURNING id`,
			postedID, dl.prodID, dl.prodName, dl.hsn, dl.rate.NumericValue(), dl.qty.NumericValue(), dl.vars, dl.pre.NumericValue(), dl.remarks, firstItemID,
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
	var internalNum, num, payRef, remarks string
	var refs [][2]string
	var bankAcctID, vnodeID, jobID *int64
	err = tx.QueryRow(ctx, `
		SELECT posted_at, internal_number, number, COALESCE("references", '[]'::jsonb), COALESCE(payment_reference, ''), bank_account_id, vnode_id, COALESCE(remarks, ''),
		       journal_id, datetime, delivery_date, transacting_party_id, journal_entry_id, job_id
		FROM finance_purchases.posted_purchases WHERE id = $1 FOR UPDATE`, postedID).
		Scan(&postedAt, &internalNum, &num, &refs, &payRef, &bankAcctID, &vnodeID, &remarks, &jid, &dt, &delDate, &vendorID, &jeID, &jobID)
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
			created_at, updated_at, posted_purchase_id, posted_at, cancelled_at, internal_number, number, "references", payment_reference, bank_account_id, vnode_id, remarks,
			journal_id, datetime, delivery_date, transacting_party_id, reversed_journal_entry_id, reason, job_id
		) VALUES (now(), now(), $1, $2, now(), $3, $4, $5, NULLIF($6, ''), $7, $8, NULLIF($9, ''), $10, $11, $12, $13, $14, NULLIF($15, ''), $16)
		RETURNING id`,
		postedID, postedAt, internalNum, num, financecommon.NormalizeReferences(refs), payRef, bankAcctID, vnodeID, remarks, jid, dt, delDate, vendorID, revID, strings.TrimSpace(reason), jobID,
	).Scan(&cancelledID); err != nil {
		return 0, err
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO finance_purchases.cancelled_purchase_taxes (cancelled_purchase_id, tax_id)
		SELECT $1, tax_id FROM finance_purchases.posted_purchase_taxes WHERE posted_purchase_id = $2
		ON CONFLICT DO NOTHING`, cancelledID, postedID); err != nil {
		return 0, err
	}
	rows, err := tx.Query(ctx, `SELECT id FROM finance_purchases.posted_purchase_lines WHERE posted_purchase_id = $1 ORDER BY id`, postedID)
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
		var cancelledLineID int64
		if err := tx.QueryRow(ctx, `
			INSERT INTO finance_purchases.cancelled_purchase_lines (
				created_at, updated_at, cancelled_purchase_id, product_id, product_name, hsn_code, rate, quantity, variable_values, pre_tax_amount, remarks, journal_entry_item_id
			)
			SELECT now(), now(), $1, product_id, product_name, hsn_code, rate, quantity, variable_values, pre_tax_amount, remarks, journal_entry_item_id
			FROM finance_purchases.posted_purchase_lines WHERE id = $2
			RETURNING id`, cancelledID, srcLineID).Scan(&cancelledLineID); err != nil {
			return 0, err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO finance_purchases.cancelled_purchase_line_taxes (cancelled_purchase_line_id, tax_id)
			SELECT $1, tax_id FROM finance_purchases.posted_purchase_line_taxes WHERE posted_purchase_line_id = $2
			ON CONFLICT DO NOTHING`, cancelledLineID, srcLineID); err != nil {
			return 0, err
		}
	}
	if err := updateSD(ctx, tx, sdID, cancelledID); err != nil {
		return 0, err
	}
	return cancelledID, tx.Commit(ctx)
}

func searchPurchases(ctx context.Context, pool *pgxpool.Pool, tab, query string, limit int) ([]PurchaseSummary, error) {
	return searchPurchasesSorted(ctx, pool, tab, query, "id", "desc", limit)
}

func searchPurchasesSorted(ctx context.Context, pool *pgxpool.Pool, tab, query, sortKey, sortDir string, limit int) ([]PurchaseSummary, error) {
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	return searchPurchasesPage(ctx, pool, tab, purchaseFilter{Needle: pgdb.LikePattern(query)}, 0, sortKey, sortDir, limit, 0)
}

// purchaseFilter narrows a purchase list by its search box. Plain text is a substring match on the
// number (Needle); field syntax such as reference:ABC is evaluated by the tab's model into SubSQL.
type purchaseFilter struct {
	Needle  string
	SubSQL  string
	SubArgs []any
}

func purchaseModelKey(tab string) string {
	switch tab {
	case "posted":
		return "posted_purchase"
	case "cancelled":
		return "cancelled_purchase"
	default:
		return "draft_purchase"
	}
}

func purchaseTabModel(tab string) *pgdb.Model {
	return purchaseModel(purchaseModelKey(tab))
}

// purchasePlainSQL is the plain-text match over every text column of tab's table, qualified by
// alias. It uses the LIKE pattern in $1.
func purchasePlainSQL(tab, alias string) string {
	base := purchaseTabModel(tab).PlainTextMatch(alias, 1)
	prefix := ""
	if alias != "" {
		prefix = alias + "."
	}
	return "(" + base + fmt.Sprintf(` OR LOWER(COALESCE(%s"references"::text, '')) LIKE $1)`, prefix)
}

// purchaseSearchSchema is the autocomplete schema for tab's search box.
func purchaseSearchSchema(app *core.App, tab string) string {
	return pgdb.LuceneSchemaJSON(purchaseSearchModel(app, purchaseModelKey(tab)))
}

// newPurchaseFilter builds the filter for query. A query the user must fix returns a
// pgdb.SearchError.
func newPurchaseFilter(ctx context.Context, app *core.App, pool *pgxpool.Pool, tab, query string) (purchaseFilter, error) {
	query = strings.TrimSpace(query)
	if query == "" || !pgdb.IsLuceneQuery(query) {
		return purchaseFilter{Needle: pgdb.LikePattern(query)}, nil
	}
	sub, args, err := pgdb.LuceneIDSubquery(ctx, pool, purchaseSearchModel(app, purchaseModelKey(tab)), query)
	if err != nil {
		return purchaseFilter{}, err
	}
	return purchaseFilter{SubSQL: sub, SubArgs: args}, nil
}

// apply restricts sqlStr to the Lucene-matched ids; paramBase placeholders are already taken. A
// grouped statement (the page query) gets the clause before GROUP BY, the count query at the end.
func (f purchaseFilter) apply(sqlStr, tab string, paramBase int, grouped bool) (string, []any) {
	if f.SubSQL == "" {
		return sqlStr, nil
	}
	alias := map[string]string{"posted": "p", "cancelled": "c"}[tab]
	if alias == "" {
		alias = "d"
	}
	extra := fmt.Sprintf("\n\t\t\t  AND %s.id IN (%s)", alias, pgdb.ShiftPlaceholders(f.SubSQL, paramBase))
	if grouped {
		return strings.Replace(sqlStr, "\n\t\t\tGROUP BY", extra+"\n\t\t\tGROUP BY", 1), f.SubArgs
	}
	return sqlStr + extra, f.SubArgs
}

// countPurchases returns how many purchases of tab match query, ignoring paging.
func countPurchases(ctx context.Context, pool *pgxpool.Pool, tab string, f purchaseFilter, partyID int64) (int64, error) {
	var sqlStr string
	switch tab {
	case "posted":
		sqlStr = `SELECT COUNT(*) FROM finance_purchases.posted_purchases p
			WHERE NOT EXISTS (SELECT 1 FROM finance_purchases.cancelled_purchases c WHERE c.posted_purchase_id = p.id)
			  AND ($1 = '' OR ` + purchasePlainSQL(tab, "p") + `)
			  AND ($2::bigint = 0 OR p.transacting_party_id = $2)`
	case "cancelled":
		sqlStr = `SELECT COUNT(*) FROM finance_purchases.cancelled_purchases c
			WHERE ($1 = '' OR ` + purchasePlainSQL(tab, "c") + `)
			  AND ($2::bigint = 0 OR c.transacting_party_id = $2)`
	default:
		sqlStr = `SELECT COUNT(*) FROM finance_purchases.draft_purchases d
			WHERE NOT EXISTS (SELECT 1 FROM finance_purchases.posted_purchases p WHERE p.draft_purchase_id = d.id)
			  AND ($1 = '' OR ` + purchasePlainSQL(tab, "d") + `)
			  AND ($2::bigint = 0 OR d.transacting_party_id = $2)`
	}
	sqlStr, extra := f.apply(sqlStr, tab, 2, false)
	var n int64
	if err := pool.QueryRow(ctx, sqlStr, append([]any{f.Needle, partyID}, extra...)...).Scan(&n); err != nil {
		return 0, err
	}
	return n, nil
}

// searchPurchasesPage returns one page of purchases of tab: limit rows after skipping offset.
func searchPurchasesPage(ctx context.Context, pool *pgxpool.Pool, tab string, f purchaseFilter, partyID int64, sortKey, sortDir string, limit, offset int) ([]PurchaseSummary, error) {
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
		case "internal_number":
			return fmt.Sprintf("%s.internal_number %s, %s.id %s", alias, dir, alias, dir)
		case "number":
			if nullableNum {
				return fmt.Sprintf("COALESCE(%s.number, '') COLLATE public.natural_sort %s, %s.id %s", alias, dir, alias, dir)
			}
			return fmt.Sprintf("%s.number %s, %s.id %s", alias, dir, alias, dir)
		case "transacting_party":
			return fmt.Sprintf("MAX(CASE WHEN v.is_individual THEN COALESCE(v_ct.name, '') ELSE COALESCE(v_co.name, '') END) %s, %s.id %s", dir, alias, dir)
		case "date":
			return fmt.Sprintf("%s.datetime %s, %s.id %s", alias, dir, alias, dir)
		case "delivery_date":
			return fmt.Sprintf("%s.delivery_date %s NULLS LAST, %s.id %s", alias, dir, alias, dir)
		case "references":
			return fmt.Sprintf("COALESCE(%s.\"references\"::text, '[]') %s, %s.id %s", alias, dir, alias, dir)
		case "payment_reference":
			return fmt.Sprintf("COALESCE(%s.payment_reference, '') %s, %s.id %s", alias, dir, alias, dir)
		case "bank_account":
			return fmt.Sprintf("MAX(COALESCE(ba.name, '')) %s, %s.id %s", dir, alias, dir)
		case "vnode":
			return fmt.Sprintf("COALESCE(%s.vnode_id, 0) %s, %s.id %s", alias, dir, alias, dir)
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
			LEFT JOIN transacting_party.transacting_parties v ON v.id = %s.transacting_party_id
			LEFT JOIN companies.companies v_co ON v_co.id = v.company_id
			LEFT JOIN contacts.contacts v_ct ON v_ct.id = v.individual_id`, alias)
		}
		return j
	}
	var sqlStr string
	switch tab {
	case "posted":
		tot := totalExprFor("p", "finance_purchases.posted_purchase_lines", "posted_purchase_id", "finance_purchases.posted_purchase_line_taxes", "posted_purchase_line_id", "finance_purchases.posted_purchase_taxes", "posted_purchase_id")
		sqlStr = fmt.Sprintf(`SELECT p.id, 'posted', p.internal_number, p.number, p.transacting_party_id, p.datetime, p.delivery_date,
			       COALESCE(p."references", '[]'::jsonb), COALESCE(p.payment_reference, ''), p.bank_account_id, MAX(COALESCE(ba.name, '')), MAX(COALESCE(ba.account_number, '')), MAX(COALESCE(bk.bank_name, '')), p.vnode_id, COALESCE(p.remarks, ''),
			       %s
			FROM finance_purchases.posted_purchases p
			LEFT JOIN finance_purchases.posted_purchase_lines l ON l.posted_purchase_id = p.id%s
			WHERE NOT EXISTS (SELECT 1 FROM finance_purchases.cancelled_purchases c WHERE c.posted_purchase_id = p.id)
			  AND ($1 = '' OR `+purchasePlainSQL(tab, "p")+`)
			  AND ($4::bigint = 0 OR p.transacting_party_id = $4)
			GROUP BY p.id ORDER BY %s LIMIT $2 OFFSET $3`, tot, extraJoins("p"), orderExpr("p", false, tot))
	case "cancelled":
		tot := totalExprFor("c", "finance_purchases.cancelled_purchase_lines", "cancelled_purchase_id", "finance_purchases.cancelled_purchase_line_taxes", "cancelled_purchase_line_id", "finance_purchases.cancelled_purchase_taxes", "cancelled_purchase_id")
		sqlStr = fmt.Sprintf(`SELECT c.id, 'cancelled', c.internal_number, c.number, c.transacting_party_id, c.datetime, c.delivery_date,
			       COALESCE(c."references", '[]'::jsonb), COALESCE(c.payment_reference, ''), c.bank_account_id, MAX(COALESCE(ba.name, '')), MAX(COALESCE(ba.account_number, '')), MAX(COALESCE(bk.bank_name, '')), c.vnode_id, COALESCE(c.remarks, ''),
			       %s
			FROM finance_purchases.cancelled_purchases c
			LEFT JOIN finance_purchases.cancelled_purchase_lines l ON l.cancelled_purchase_id = c.id%s
			WHERE ($1 = '' OR `+purchasePlainSQL(tab, "c")+`)
			  AND ($4::bigint = 0 OR c.transacting_party_id = $4)
			GROUP BY c.id ORDER BY %s LIMIT $2 OFFSET $3`, tot, extraJoins("c"), orderExpr("c", false, tot))
	default:
		tot := totalExprFor("d", "finance_purchases.draft_purchase_lines", "draft_purchase_id", "finance_purchases.draft_purchase_line_taxes", "draft_purchase_line_id", "finance_purchases.draft_purchase_taxes", "draft_purchase_id")
		sqlStr = fmt.Sprintf(`SELECT d.id, 'draft', d.internal_number, COALESCE(d.number, ''), d.transacting_party_id, d.datetime, d.delivery_date,
			       COALESCE(d."references", '[]'::jsonb), COALESCE(d.payment_reference, ''), d.bank_account_id, MAX(COALESCE(ba.name, '')), MAX(COALESCE(ba.account_number, '')), MAX(COALESCE(bk.bank_name, '')), d.vnode_id, COALESCE(d.remarks, ''),
			       %s
			FROM finance_purchases.draft_purchases d
			LEFT JOIN finance_purchases.draft_purchase_lines l ON l.draft_purchase_id = d.id%s
			WHERE NOT EXISTS (SELECT 1 FROM finance_purchases.posted_purchases p WHERE p.draft_purchase_id = d.id)
			  AND ($1 = '' OR `+purchasePlainSQL(tab, "d")+`)
			  AND ($4::bigint = 0 OR d.transacting_party_id = $4)
			GROUP BY d.id ORDER BY %s LIMIT $2 OFFSET $3`, tot, extraJoins("d"), orderExpr("d", true, tot))
	}
	sqlStr, extra := f.apply(sqlStr, tab, 4, true)
	rows, err := pool.Query(ctx, sqlStr, append([]any{f.Needle, limit, offset, partyID}, extra...)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []PurchaseSummary
	for rows.Next() {
		var s PurchaseSummary
		var baName, baNum, baBank string
		if err := rows.Scan(&s.ID, &s.Kind, &s.InternalNumber, &s.Number, &s.TransactingPartyID, &s.Datetime, &s.DeliveryDate, &s.References, &s.PaymentReference, &s.BankAccountID, &baName, &baNum, &baBank, &s.VNodeID, &s.Remarks, &s.Total); err != nil {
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
