package lib

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lariv-in/lariv/core"
	financecommon "github.com/lariv-in/lariv/plugins/finance_common/lib"
	formula "github.com/lariv-in/lariv/plugins/lariv_formula/lib"
)

const CustomSourceDocType = "p_finance_accounts.CustomSourceDoc"

func installServices(app *core.App) {
	app.SetItem(CreateSourceDocFunc(func(ctx context.Context, tx pgx.Tx, docType string, docID int64) (int64, error) {
		var id int64
		err := tx.QueryRow(ctx,
			`INSERT INTO finance_accounts.source_docs (created_at, updated_at, source_doc_type, source_doc_id)
			 VALUES (now(), now(), $1, $2) RETURNING id`,
			docType, docID,
		).Scan(&id)
		return id, err
	}), busNamespace, "services", "create_source_doc")

	app.SetItem(UpdateSourceDocIDFunc(func(ctx context.Context, tx pgx.Tx, sourceDocID, docID int64) error {
		_, err := tx.Exec(ctx,
			`UPDATE finance_accounts.source_docs SET source_doc_id = $1, updated_at = now() WHERE id = $2`,
			docID, sourceDocID,
		)
		return err
	}), busNamespace, "services", "update_source_doc_id")

	app.SetItem(InsertJournalEntryFunc(func(ctx context.Context, tx pgx.Tx, dtAny any, sourceDocID, journalID int64, lines []JournalLineSpec) (int64, []int64, error) {
		dt, ok := dtAny.(time.Time)
		if !ok {
			return 0, nil, errors.New("datetime must be time.Time")
		}
		if err := validateJournalLinesTx(ctx, tx, lines); err != nil {
			return 0, nil, err
		}

		var entryID int64
		err := tx.QueryRow(ctx,
			`INSERT INTO finance_accounts.journal_entries (created_at, updated_at, datetime, source_doc_id, journal_id)
			 VALUES (now(), now(), $1, $2, $3) RETURNING id`,
			dt, sourceDocID, journalID,
		).Scan(&entryID)
		if err != nil {
			return 0, nil, err
		}

		itemIDs := make([]int64, 0, len(lines))
		var batch pgx.Batch
		for _, l := range lines {
			batch.Queue(
				`INSERT INTO finance_accounts.journal_entry_items (created_at, updated_at, datetime, account_id, amount, journal_entry_id)
				 VALUES (now(), now(), $1, $2, $3, $4) RETURNING id`,
				dt, l.AccountID, l.Amount.NumericValue(), entryID,
			)
		}
		br := tx.SendBatch(ctx, &batch)
		for range lines {
			var itemID int64
			if err := br.QueryRow().Scan(&itemID); err != nil {
				_ = br.Close()
				return 0, nil, err
			}
			itemIDs = append(itemIDs, itemID)
		}
		if err := br.Close(); err != nil {
			return 0, nil, err
		}
		return entryID, itemIDs, nil
	}), busNamespace, "services", "insert_journal_entry")

	app.SetItem(CreateReversingJournalEntryFunc(func(ctx context.Context, tx pgx.Tx, dtAny any, sourceDocID, originalEntryID int64, overrideLines []JournalLineSpec) (int64, error) {
		dt, ok := dtAny.(time.Time)
		if !ok {
			return 0, errors.New("datetime must be time.Time")
		}
		var journalID int64
		if err := tx.QueryRow(ctx, `SELECT journal_id FROM finance_accounts.journal_entries WHERE id = $1`, originalEntryID).Scan(&journalID); err != nil {
			return 0, fmt.Errorf("load original journal entry %d: %w", originalEntryID, err)
		}

		lines := overrideLines
		if len(lines) == 0 {
			rows, err := tx.Query(ctx, `SELECT account_id, amount FROM finance_accounts.journal_entry_items WHERE journal_entry_id = $1 ORDER BY id`, originalEntryID)
			if err != nil {
				return 0, err
			}
			for rows.Next() {
				var acctID int64
				var amt formula.Decimal
				if err := rows.Scan(&acctID, &amt); err != nil {
					rows.Close()
					return 0, err
				}
				lines = append(lines, JournalLineSpec{AccountID: acctID, Amount: amt.Neg()})
			}
			if err := rows.Err(); err != nil {
				rows.Close()
				return 0, err
			}
			rows.Close()
		}

		insertFn, _ := app.GetItem[InsertJournalEntryFunc](busNamespace, "services", "insert_journal_entry")
		entryID, _, err := insertFn(ctx, tx, dt, sourceDocID, journalID, lines)
		return entryID, err
	}), busNamespace, "services", "create_reversing_journal_entry")

	app.SetItem(DeleteMutableJournalEntryFunc(func(ctx context.Context, entryID int64) error {
		pool, err := poolFromBus(app)
		if err != nil {
			return err
		}
		_, err = withTx(ctx, pool, func(tx pgx.Tx) (struct{}, error) {
			var isMutable bool
			var sourceDocID int64
			err := tx.QueryRow(ctx, `
				SELECT j.is_mutable, je.source_doc_id
				FROM finance_accounts.journal_entries je
				JOIN finance_accounts.journals j ON j.id = je.journal_id
				WHERE je.id = $1
				FOR UPDATE OF je`, entryID).Scan(&isMutable, &sourceDocID)
			if err != nil {
				return struct{}{}, err
			}
			if !isMutable {
				return struct{}{}, errors.New("journal entry belongs to an immutable journal and cannot be deleted")
			}
			if _, err := tx.Exec(ctx, `DELETE FROM finance_accounts.journal_entry_items WHERE journal_entry_id = $1`, entryID); err != nil {
				return struct{}{}, err
			}
			if _, err := tx.Exec(ctx, `DELETE FROM finance_accounts.journal_entries WHERE id = $1`, entryID); err != nil {
				return struct{}{}, err
			}
			if _, err := tx.Exec(ctx, `DELETE FROM finance_accounts.source_docs WHERE id = $1`, sourceDocID); err != nil {
				return struct{}{}, err
			}
			return struct{}{}, nil
		})
		return err
	}), busNamespace, "services", "delete_mutable_journal_entry")

	app.SetItem(DefaultCurrencyFormatFunc(func(ctx context.Context) (CurrencyFormat, error) {
		pool, err := poolFromBus(app)
		if err != nil {
			return CurrencyFormat{}, err
		}
		var out CurrencyFormat
		err = pool.QueryRow(ctx, `
			SELECT c.id, c.symbol, c.minor_unit
			FROM finance_accounts.accounting_preferences p
			JOIN finance_accounts.currencies c ON c.id = p.default_currency_id
			WHERE p.id = 1`).Scan(&out.CurrencyID, &out.Symbol, &out.MinorUnit)
		if errors.Is(err, pgx.ErrNoRows) {
			err = pool.QueryRow(ctx, `SELECT id, symbol, minor_unit FROM finance_accounts.currencies WHERE code = 356 LIMIT 1`).
				Scan(&out.CurrencyID, &out.Symbol, &out.MinorUnit)
			if errors.Is(err, pgx.ErrNoRows) {
				return CurrencyFormat{Symbol: "", MinorUnit: 2}, nil
			}
		}
		return out, err
	}), busNamespace, "services", "default_currency_format")

	app.SetItem(EnsureLeafAccountsFunc(func(ctx context.Context, accountIDs []int64) error {
		pool, err := poolFromBus(app)
		if err != nil {
			return err
		}
		return ensureLeafAccountsPool(ctx, pool, accountIDs)
	}), busNamespace, "services", "ensure_leaf_accounts")

	app.SetItem(AccountLabelsFunc(func(ctx context.Context, accountIDs []int64) (map[int64]string, error) {
		pool, err := poolFromBus(app)
		if err != nil {
			return nil, err
		}
		return loadAccountLabels(ctx, pool, accountIDs)
	}), busNamespace, "services", "account_labels")

	app.SetItem(JournalLabelsFunc(func(ctx context.Context, journalIDs []int64) (map[int64]string, error) {
		pool, err := poolFromBus(app)
		if err != nil {
			return nil, err
		}
		return loadJournalLabels(ctx, pool, journalIDs)
	}), busNamespace, "services", "journal_labels")

	app.SetItem(DefaultJournalIDFunc(func(ctx context.Context) (int64, error) {
		pool, err := poolFromBus(app)
		if err != nil {
			return 0, err
		}
		var id int64
		err = pool.QueryRow(ctx, `SELECT id FROM finance_accounts.journals WHERE is_active = true ORDER BY id LIMIT 1`).Scan(&id)
		return id, err
	}), busNamespace, "services", "default_journal_id")

	app.SetItem(AccountBalanceFunc(func(ctx context.Context, accountID int64) (formula.Decimal, error) {
		pool, err := poolFromBus(app)
		if err != nil {
			return formula.Zero, err
		}
		return computeAccountBalance(ctx, pool, accountID)
	}), busNamespace, "services", "account_balance")
}

func ensureLeafAccountsTx(ctx context.Context, tx pgx.Tx, ids []int64) error {
	if len(ids) == 0 {
		return nil
	}
	rows, err := tx.Query(ctx, `SELECT id, name, is_group FROM finance_accounts.accounts WHERE id = ANY($1)`, ids)
	if err != nil {
		return err
	}
	defer rows.Close()
	found := make(map[int64]bool, len(ids))
	for rows.Next() {
		var id int64
		var name string
		var isGroup bool
		if err := rows.Scan(&id, &name, &isGroup); err != nil {
			return err
		}
		if isGroup {
			return fmt.Errorf("account %q is a group account and cannot be posted to", name)
		}
		found[id] = true
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for _, id := range ids {
		if !found[id] {
			return fmt.Errorf("account %d not found", id)
		}
	}
	return nil
}

func ensureLeafAccountsPool(ctx context.Context, pool *pgxpool.Pool, ids []int64) error {
	if len(ids) == 0 {
		return nil
	}
	rows, err := pool.Query(ctx, `SELECT id, name, is_group FROM finance_accounts.accounts WHERE id = ANY($1)`, ids)
	if err != nil {
		return err
	}
	defer rows.Close()
	found := make(map[int64]bool, len(ids))
	for rows.Next() {
		var id int64
		var name string
		var isGroup bool
		if err := rows.Scan(&id, &name, &isGroup); err != nil {
			return err
		}
		if isGroup {
			return fmt.Errorf("account %q is a group account and cannot be posted to", name)
		}
		found[id] = true
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for _, id := range ids {
		if !found[id] {
			return fmt.Errorf("account %d not found", id)
		}
	}
	return nil
}

func loadAccountLabels(ctx context.Context, pool *pgxpool.Pool, ids []int64) (map[int64]string, error) {
	out := make(map[int64]string, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := pool.Query(ctx, `SELECT id, code, name FROM finance_accounts.accounts WHERE id = ANY($1)`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var code int32
		var name string
		if err := rows.Scan(&id, &code, &name); err != nil {
			return nil, err
		}
		out[id] = fmt.Sprintf("%d — %s", code, name)
	}
	return out, rows.Err()
}

func loadJournalLabels(ctx context.Context, pool *pgxpool.Pool, ids []int64) (map[int64]string, error) {
	out := make(map[int64]string, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := pool.Query(ctx, `SELECT id, name FROM finance_accounts.journals WHERE id = ANY($1)`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var name string
		if err := rows.Scan(&id, &name); err != nil {
			return nil, err
		}
		out[id] = name
	}
	return out, rows.Err()
}

func computeAccountBalance(ctx context.Context, pool *pgxpool.Pool, accountID int64) (formula.Decimal, error) {
	var bal formula.Decimal
	err := pool.QueryRow(ctx, `
		WITH RECURSIVE sub AS (
			SELECT id FROM finance_accounts.accounts WHERE id = $1
			UNION ALL
			SELECT a.id FROM finance_accounts.accounts a JOIN sub s ON a.parent_id = s.id
		)
		SELECT COALESCE(SUM(jei.amount), 0)
		FROM finance_accounts.journal_entry_items jei
		JOIN sub ON sub.id = jei.account_id`, accountID).Scan(&bal)
	return bal, err
}

func validateJournalLinesTx(ctx context.Context, tx pgx.Tx, lines []JournalLineSpec) error {
	if len(lines) == 0 {
		return errors.New("at least one journal line is required")
	}
	eval := make([]financecommon.EvaluatedTemplateLine, 0, len(lines))
	accountIDs := make([]int64, 0, len(lines))
	for _, l := range lines {
		if l.AccountID <= 0 {
			return errors.New("journal line account_id must be positive")
		}
		eval = append(eval, financecommon.EvaluatedTemplateLine{AccountID: l.AccountID, Amount: l.Amount})
		accountIDs = append(accountIDs, l.AccountID)
	}
	if err := financecommon.ValidateLinesBalanced(eval); err != nil {
		return err
	}
	return ensureLeafAccountsTx(ctx, tx, accountIDs)
}

func updateJournalEntryItems(ctx context.Context, pool *pgxpool.Pool, entryID int64, lines []JournalLineSpec) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var dt time.Time
	if err := tx.QueryRow(ctx, `SELECT datetime FROM finance_accounts.journal_entries WHERE id = $1 FOR UPDATE`, entryID).Scan(&dt); err != nil {
		return err
	}
	if err := validateJournalLinesTx(ctx, tx, lines); err != nil {
		return err
	}

	rows, err := tx.Query(ctx, `SELECT id FROM finance_accounts.journal_entry_items WHERE journal_entry_id = $1 ORDER BY id ASC`, entryID)
	if err != nil {
		return err
	}
	var oldIDs []int64
	for rows.Next() {
		var oid int64
		if err := rows.Scan(&oid); err != nil {
			rows.Close()
			return err
		}
		oldIDs = append(oldIDs, oid)
	}
	rows.Close()

	common := len(oldIDs)
	if len(lines) < common {
		common = len(lines)
	}
	for i := 0; i < common; i++ {
		if _, err := tx.Exec(ctx, `
			UPDATE finance_accounts.journal_entry_items
			SET updated_at = now(), account_id = $1, amount = $2
			WHERE id = $3`, lines[i].AccountID, lines[i].Amount.NumericValue(), oldIDs[i]); err != nil {
			return err
		}
	}
	for i := common; i < len(lines); i++ {
		if _, err := tx.Exec(ctx, `
			INSERT INTO finance_accounts.journal_entry_items (created_at, updated_at, datetime, account_id, amount, journal_entry_id)
			VALUES (now(), now(), $1, $2, $3, $4)`, dt, lines[i].AccountID, lines[i].Amount.NumericValue(), entryID); err != nil {
			return err
		}
	}
	if len(oldIDs) > len(lines) {
		if _, err := tx.Exec(ctx, `DELETE FROM finance_accounts.journal_entry_items WHERE id = ANY($1)`, oldIDs[len(lines):]); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(ctx, `UPDATE finance_accounts.journal_entries SET updated_at = now() WHERE id = $1`, entryID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
