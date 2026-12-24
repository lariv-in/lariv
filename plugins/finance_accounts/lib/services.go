package lib

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lariv-in/lariv/core"
	financecommon "github.com/lariv-in/lariv/plugins/finance_common/lib"
	formula "github.com/lariv-in/lariv/plugins/lariv_formula/lib"
)

// CustomSourceDocType is the source_docs.source_doc_type value used for manual
// custom transactions stored in finance_accounts.custom_source_docs.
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
		handlers := sourceDocHandlers(app)
		_, err = withTx(ctx, pool, func(tx pgx.Tx) (struct{}, error) {
			var isMutable bool
			var sourceDocID, sdDocID int64
			var sdType string
			err := tx.QueryRow(ctx, `
				SELECT j.is_mutable, je.source_doc_id, sd.source_doc_type, sd.source_doc_id
				FROM finance_accounts.journal_entries je
				JOIN finance_accounts.journals j ON j.id = je.journal_id
				JOIN finance_accounts.source_docs sd ON sd.id = je.source_doc_id
				WHERE je.id = $1
				FOR UPDATE OF je`, entryID).Scan(&isMutable, &sourceDocID, &sdType, &sdDocID)
			if err != nil {
				return struct{}{}, err
			}
			if !isMutable {
				return struct{}{}, errors.New("journal entry belongs to an immutable journal and cannot be deleted")
			}
			if h, ok := handlers[sdType]; ok && h.DeleteSourceDoc != nil && sdDocID > 0 {
				if err := h.DeleteSourceDoc(ctx, tx, sdDocID); err != nil {
					return struct{}{}, err
				}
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

	app.SetItem(PreviewDeleteJournalEntryFunc(func(ctx context.Context, entryID int64) (JournalEntryDeletePreview, error) {
		pool, err := poolFromBus(app)
		if err != nil {
			return JournalEntryDeletePreview{}, err
		}
		return previewDeleteJournalEntry(ctx, app, pool, entryID)
	}), busNamespace, "services", "preview_delete_journal_entry")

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

	app.SetItem(GetAccountFunc(func(ctx context.Context, id int64) (Account, error) {
		if id <= 0 {
			return Account{}, errors.New("account id must be positive")
		}
		pool, err := poolFromBus(app)
		if err != nil {
			return Account{}, err
		}
		return getAccount(ctx, pool, id)
	}), busNamespace, "services", "get_account")

	app.SetItem(SearchAccountsFunc(func(ctx context.Context, filter AccountSearch) ([]Account, error) {
		pool, err := poolFromBus(app)
		if err != nil {
			return nil, err
		}
		return searchAccounts(ctx, pool, filter)
	}), busNamespace, "services", "search_accounts")

	app.SetItem(CreateAccountFunc(func(ctx context.Context, input AccountWrite) (Account, error) {
		pool, err := poolFromBus(app)
		if err != nil {
			return Account{}, err
		}
		return createAccount(ctx, pool, input)
	}), busNamespace, "services", "create_account")

	app.SetItem(UpdateAccountFunc(func(ctx context.Context, id int64, input AccountWrite) (Account, error) {
		pool, err := poolFromBus(app)
		if err != nil {
			return Account{}, err
		}
		return updateAccount(ctx, pool, id, input)
	}), busNamespace, "services", "update_account")

	app.SetItem(DeleteAccountFunc(func(ctx context.Context, id int64) error {
		pool, err := poolFromBus(app)
		if err != nil {
			return err
		}
		return deleteAccount(ctx, pool, id)
	}), busNamespace, "services", "delete_account")

	app.SetItem(GetAccountingPreferencesFunc(func(ctx context.Context) (AccountingPreferencesInfo, error) {
		pool, err := poolFromBus(app)
		if err != nil {
			return AccountingPreferencesInfo{}, err
		}
		return getAccountingPreferences(ctx, app, pool)
	}), busNamespace, "services", "get_accounting_preferences")

	app.SetItem(UpdateAccountingPreferencesFunc(func(ctx context.Context, update AccountingPreferencesUpdate) (AccountingPreferencesInfo, error) {
		pool, err := poolFromBus(app)
		if err != nil {
			return AccountingPreferencesInfo{}, err
		}
		return updateAccountingPreferences(ctx, app, pool, update)
	}), busNamespace, "services", "update_accounting_preferences")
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
	if err := overwriteJournalEntryTx(ctx, tx, entryID, nil, lines); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// overwriteJournalEntryTx replaces the lines of an existing entry in place. Items are
// reused by position so that documents referencing an item (for example the first one)
// keep a valid reference; surplus items are deleted and missing ones inserted.
// newDatetime, when non-nil, also moves the entry and all of its items to that datetime.
func overwriteJournalEntryTx(ctx context.Context, tx pgx.Tx, entryID int64, newDatetime *time.Time, lines []JournalLineSpec) error {
	var dt time.Time
	if err := tx.QueryRow(ctx, `SELECT datetime FROM finance_accounts.journal_entries WHERE id = $1 FOR UPDATE`, entryID).Scan(&dt); err != nil {
		return err
	}
	if newDatetime != nil {
		dt = *newDatetime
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

	common := min(len(lines), len(oldIDs))
	for i := range common {
		if _, err := tx.Exec(ctx, `
			UPDATE finance_accounts.journal_entry_items
			SET updated_at = now(), datetime = $1, account_id = $2, amount = $3
			WHERE id = $4`, dt, lines[i].AccountID, lines[i].Amount.NumericValue(), oldIDs[i]); err != nil {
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
	if _, err := tx.Exec(ctx, `UPDATE finance_accounts.journal_entries SET updated_at = now(), datetime = $1 WHERE id = $2`, dt, entryID); err != nil {
		return err
	}
	return nil
}

// ReversedJournalLines returns the items of entryID with every amount negated,
// which is what a reversing document (credit note, cancellation) posts.
func ReversedJournalLines(ctx context.Context, tx pgx.Tx, entryID int64) ([]JournalLineSpec, error) {
	rows, err := tx.Query(ctx, `SELECT account_id, amount FROM finance_accounts.journal_entry_items WHERE journal_entry_id = $1 ORDER BY id`, entryID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var lines []JournalLineSpec
	for rows.Next() {
		var acctID int64
		var amt formula.Decimal
		if err := rows.Scan(&acctID, &amt); err != nil {
			return nil, err
		}
		lines = append(lines, JournalLineSpec{AccountID: acctID, Amount: amt.Neg()})
	}
	return lines, rows.Err()
}

// regenerateJournal rebuilds, in a single transaction, every journal entry of the journal
// from its source document: each document's GenerateJournalEntryItems is called and the
// existing entry is overwritten with the result. Documents that cannot be regenerated
// (no backing document, or no generator) keep their entries. It returns how many entries
// were overwritten.
func regenerateJournal(ctx context.Context, app *core.App, pool *pgxpool.Pool, journalID int64) (int, error) {
	handlers := sourceDocHandlers(app)
	return withTx(ctx, pool, func(tx pgx.Tx) (int, error) {
		var locked int64
		if err := tx.QueryRow(ctx, `SELECT id FROM finance_accounts.journals WHERE id = $1 FOR UPDATE`, journalID).Scan(&locked); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return 0, fmt.Errorf("journal %d not found", journalID)
			}
			return 0, err
		}

		type docRef struct {
			id      int64
			docType string
			docID   int64
		}
		rows, err := tx.Query(ctx, `
			SELECT DISTINCT sd.id, sd.source_doc_type, sd.source_doc_id
			FROM finance_accounts.journal_entries je
			JOIN finance_accounts.source_docs sd ON sd.id = je.source_doc_id
			WHERE je.journal_id = $1
			ORDER BY sd.id`, journalID)
		if err != nil {
			return 0, err
		}
		var docs []docRef
		for rows.Next() {
			var d docRef
			if err := rows.Scan(&d.id, &d.docType, &d.docID); err != nil {
				rows.Close()
				return 0, err
			}
			docs = append(docs, d)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return 0, err
		}

		regenerated := 0
		for _, d := range docs {
			if d.docID <= 0 {
				continue
			}
			label := fmt.Sprintf("source document %d (%s #%d)", d.id, d.docType, d.docID)
			h, ok := handlers[d.docType]
			if !ok {
				return 0, fmt.Errorf("%s has an unknown type", label)
			}
			if h.GenerateJournalEntryItems == nil {
				continue
			}
			gen, err := h.GenerateJournalEntryItems(ctx, tx, d.docID)
			if err != nil {
				return 0, fmt.Errorf("generate journal entry items for %s: %w", label, err)
			}
			if len(gen.Lines) == 0 {
				return 0, fmt.Errorf("%s produced no journal lines", label)
			}

			entryRows, err := tx.Query(ctx, `SELECT id FROM finance_accounts.journal_entries WHERE source_doc_id = $1 AND journal_id = $2 ORDER BY id`, d.id, journalID)
			if err != nil {
				return 0, err
			}
			var entryIDs []int64
			for entryRows.Next() {
				var eid int64
				if err := entryRows.Scan(&eid); err != nil {
					entryRows.Close()
					return 0, err
				}
				entryIDs = append(entryIDs, eid)
			}
			entryRows.Close()
			if err := entryRows.Err(); err != nil {
				return 0, err
			}
			if len(entryIDs) != 1 {
				return 0, fmt.Errorf("%s has %d entries in this journal, expected 1", label, len(entryIDs))
			}
			dt := gen.Datetime
			if err := overwriteJournalEntryTx(ctx, tx, entryIDs[0], &dt, gen.Lines); err != nil {
				return 0, fmt.Errorf("overwrite journal entry %d of %s: %w", entryIDs[0], label, err)
			}
			regenerated++
		}
		return regenerated, nil
	})
}

// copyJournal creates a new journal with the same name (suffixed), currency and flags.
// Entries are not copied. It returns the new journal's id and name.
func copyJournal(ctx context.Context, pool *pgxpool.Pool, journalID int64) (int64, string, error) {
	var id int64
	var name string
	err := pool.QueryRow(ctx, `
		INSERT INTO finance_accounts.journals (created_at, updated_at, name, is_active, is_mutable, currency_id)
		SELECT now(), now(), name || ' (copy)', is_active, is_mutable, currency_id
		FROM finance_accounts.journals WHERE id = $1
		RETURNING id, name`, journalID).Scan(&id, &name)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, "", fmt.Errorf("journal %d not found", journalID)
	}
	return id, name, err
}

func validateAccountWrite(input AccountWrite) (AccountWrite, error) {
	input.Name = strings.TrimSpace(input.Name)
	if input.Name == "" {
		return AccountWrite{}, errors.New("name is required")
	}
	if input.Code <= 0 {
		return AccountWrite{}, errors.New("code must be a positive integer")
	}
	if input.BalanceType != BalanceDebit && input.BalanceType != BalanceCredit {
		return AccountWrite{}, errors.New("balance_type must be Debit or Credit")
	}
	if input.ParentID != nil && *input.ParentID <= 0 {
		return AccountWrite{}, errors.New("parent_id must be a positive integer")
	}
	return input, nil
}

func getAccount(ctx context.Context, pool *pgxpool.Pool, id int64) (Account, error) {
	var acct Account
	var btype string
	err := pool.QueryRow(ctx, `
		SELECT id, created_at, updated_at, name, code, is_group, balance_type::text, parent_id
		FROM finance_accounts.accounts WHERE id = $1`, id,
	).Scan(&acct.ID, &acct.CreatedAt, &acct.UpdatedAt, &acct.Name, &acct.Code, &acct.IsGroup, &btype, &acct.ParentID)
	if errors.Is(err, pgx.ErrNoRows) {
		return Account{}, fmt.Errorf("account %d not found", id)
	}
	if err != nil {
		return Account{}, err
	}
	acct.BalanceType = BalanceType(btype)
	return acct, nil
}

func searchAccounts(ctx context.Context, pool *pgxpool.Pool, filter AccountSearch) ([]Account, error) {
	limit := filter.Limit
	if limit <= 0 {
		limit = 20
	} else if limit > 50 {
		limit = 50
	}
	clauses := []string{"TRUE"}
	var args []any
	if q := strings.TrimSpace(filter.Query); q != "" {
		args = append(args, "%"+q+"%")
		n := len(args)
		clauses = append(clauses, fmt.Sprintf("(name ILIKE $%d OR code::text ILIKE $%d)", n, n))
	}
	if filter.ParentID != nil {
		args = append(args, *filter.ParentID)
		clauses = append(clauses, fmt.Sprintf("parent_id = $%d", len(args)))
	}
	if filter.IsGroup != nil {
		args = append(args, *filter.IsGroup)
		clauses = append(clauses, fmt.Sprintf("is_group = $%d", len(args)))
	}
	args = append(args, limit)
	sql := fmt.Sprintf(`
		SELECT id, created_at, updated_at, name, code, is_group, balance_type::text, parent_id
		FROM finance_accounts.accounts
		WHERE %s
		ORDER BY code ASC, id ASC
		LIMIT $%d`, strings.Join(clauses, " AND "), len(args))
	rows, err := pool.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Account
	for rows.Next() {
		var a Account
		var btype string
		if err := rows.Scan(&a.ID, &a.CreatedAt, &a.UpdatedAt, &a.Name, &a.Code, &a.IsGroup, &btype, &a.ParentID); err != nil {
			return nil, err
		}
		a.BalanceType = BalanceType(btype)
		out = append(out, a)
	}
	return out, rows.Err()
}

func createAccount(ctx context.Context, pool *pgxpool.Pool, input AccountWrite) (Account, error) {
	input, err := validateAccountWrite(input)
	if err != nil {
		return Account{}, err
	}
	acct, err := withTx(ctx, pool, func(tx pgx.Tx) (Account, error) {
		var pArg any
		if input.ParentID != nil {
			var pGroup bool
			if err := tx.QueryRow(ctx, `SELECT is_group FROM finance_accounts.accounts WHERE id = $1`, *input.ParentID).Scan(&pGroup); err != nil {
				return Account{}, errors.New("parent account not found")
			}
			if !pGroup {
				return Account{}, errors.New("parent account must be a group account")
			}
			pArg = *input.ParentID
		}
		var out Account
		var btype string
		err := tx.QueryRow(ctx, `
			INSERT INTO finance_accounts.accounts (created_at, updated_at, name, code, is_group, balance_type, parent_id)
			VALUES (now(), now(), $1, $2, $3, $4::finance_accounts.balance_type, $5)
			RETURNING id, created_at, updated_at, name, code, is_group, balance_type::text, parent_id`,
			input.Name, input.Code, input.IsGroup, string(input.BalanceType), pArg,
		).Scan(&out.ID, &out.CreatedAt, &out.UpdatedAt, &out.Name, &out.Code, &out.IsGroup, &btype, &out.ParentID)
		if err != nil {
			return Account{}, errors.New(friendlyDBError(err))
		}
		out.BalanceType = BalanceType(btype)
		return out, nil
	})
	return acct, err
}

func previewDeleteJournalEntry(ctx context.Context, app *core.App, pool *pgxpool.Pool, entryID int64) (JournalEntryDeletePreview, error) {
	if entryID <= 0 {
		return JournalEntryDeletePreview{}, errors.New("journal entry id must be positive")
	}
	var out JournalEntryDeletePreview
	err := pool.QueryRow(ctx, `
		SELECT je.id, je.datetime, je.journal_id, j.name, j.is_mutable,
		       je.source_doc_id, sd.source_doc_type, sd.source_doc_id
		FROM finance_accounts.journal_entries je
		JOIN finance_accounts.journals j ON j.id = je.journal_id
		JOIN finance_accounts.source_docs sd ON sd.id = je.source_doc_id
		WHERE je.id = $1`, entryID).Scan(
		&out.ID, &out.Datetime, &out.JournalID, &out.JournalName, &out.JournalIsMutable,
		&out.SourceDocRecordID, &out.SourceDocType, &out.SourceDocID,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return JournalEntryDeletePreview{}, fmt.Errorf("journal entry %d not found", entryID)
	}
	if err != nil {
		return JournalEntryDeletePreview{}, err
	}

	rows, err := pool.Query(ctx, `
		SELECT jei.id, a.id, a.code, a.name, jei.amount
		FROM finance_accounts.journal_entry_items jei
		JOIN finance_accounts.accounts a ON a.id = jei.account_id
		WHERE jei.journal_entry_id = $1
		ORDER BY jei.id ASC`, entryID)
	if err != nil {
		return JournalEntryDeletePreview{}, err
	}
	defer rows.Close()
	for rows.Next() {
		var ln JournalEntryLineInfo
		if err := rows.Scan(&ln.ID, &ln.AccountID, &ln.AccountCode, &ln.AccountName, &ln.Amount); err != nil {
			return JournalEntryDeletePreview{}, err
		}
		out.Lines = append(out.Lines, ln)
	}
	if err := rows.Err(); err != nil {
		return JournalEntryDeletePreview{}, err
	}

	if err := populateSourceDocDeletePreview(ctx, app, &out); err != nil {
		return JournalEntryDeletePreview{}, err
	}
	return out, nil
}

func populateSourceDocDeletePreview(ctx context.Context, app *core.App, out *JournalEntryDeletePreview) error {
	h, ok := sourceDocHandlers(app)[out.SourceDocType]
	if !ok {
		return nil
	}
	out.SourceDisplayName = h.DisplayName
	if out.SourceDocID <= 0 {
		return nil
	}
	out.HasDeleteHandler = h.DeleteSourceDoc != nil
	if h.LoadLabel != nil {
		if lbl, err := h.LoadLabel(ctx, out.SourceDocID); err == nil {
			out.SourceLabel = lbl
		}
	}
	if h.DetailHref != nil {
		out.SourceHref = h.DetailHref(app, out.SourceDocID)
	}
	if h.DependentDocs != nil {
		deps, err := h.DependentDocs(ctx, out.SourceDocID)
		if err != nil {
			return fmt.Errorf("load dependent docs for %s #%d: %w", out.SourceDocType, out.SourceDocID, err)
		}
		out.DependentDocs = deps
	}
	return nil
}

func updateAccount(ctx context.Context, pool *pgxpool.Pool, id int64, input AccountWrite) (Account, error) {
	if id <= 0 {
		return Account{}, errors.New("account id must be positive")
	}
	input, err := validateAccountWrite(input)
	if err != nil {
		return Account{}, err
	}
	if input.ParentID != nil && *input.ParentID == id {
		return Account{}, errors.New("an account cannot be its own parent")
	}
	return withTx(ctx, pool, func(tx pgx.Tx) (Account, error) {
		if !input.IsGroup {
			var childCount int
			if err := tx.QueryRow(ctx, `SELECT COUNT(*) FROM finance_accounts.accounts WHERE parent_id = $1`, id).Scan(&childCount); err != nil {
				return Account{}, err
			}
			if childCount > 0 {
				return Account{}, errors.New("cannot mark account as leaf while it has child accounts")
			}
		}
		var pArg any
		if input.ParentID != nil {
			var isDescendant bool
			if err := tx.QueryRow(ctx, `
				WITH RECURSIVE sub AS (
					SELECT id FROM finance_accounts.accounts WHERE id = $1
					UNION ALL
					SELECT a.id FROM finance_accounts.accounts a JOIN sub s ON a.parent_id = s.id
				) SELECT EXISTS(SELECT 1 FROM sub WHERE id = $2)`, id, *input.ParentID).Scan(&isDescendant); err != nil {
				return Account{}, err
			}
			if isDescendant {
				return Account{}, errors.New("parent account cannot be a descendant")
			}
			var pGroup bool
			if err := tx.QueryRow(ctx, `SELECT is_group FROM finance_accounts.accounts WHERE id = $1`, *input.ParentID).Scan(&pGroup); err != nil {
				return Account{}, errors.New("parent account not found")
			}
			if !pGroup {
				return Account{}, errors.New("parent account must be a group account")
			}
			pArg = *input.ParentID
		}
		var out Account
		var btype string
		err := tx.QueryRow(ctx, `
			UPDATE finance_accounts.accounts
			SET updated_at = now(), name = $1, code = $2, is_group = $3, balance_type = $4::finance_accounts.balance_type, parent_id = $5
			WHERE id = $6
			RETURNING id, created_at, updated_at, name, code, is_group, balance_type::text, parent_id`,
			input.Name, input.Code, input.IsGroup, string(input.BalanceType), pArg, id,
		).Scan(&out.ID, &out.CreatedAt, &out.UpdatedAt, &out.Name, &out.Code, &out.IsGroup, &btype, &out.ParentID)
		if errors.Is(err, pgx.ErrNoRows) {
			return Account{}, fmt.Errorf("account %d not found", id)
		}
		if err != nil {
			return Account{}, errors.New(friendlyDBError(err))
		}
		out.BalanceType = BalanceType(btype)
		return out, nil
	})
}

func deleteAccount(ctx context.Context, pool *pgxpool.Pool, id int64) error {
	if id <= 0 {
		return errors.New("account id must be positive")
	}
	_, err := withTx(ctx, pool, func(tx pgx.Tx) (struct{}, error) {
		var exists int
		if err := tx.QueryRow(ctx, `SELECT 1 FROM finance_accounts.accounts WHERE id = $1 FOR UPDATE`, id).Scan(&exists); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return struct{}{}, fmt.Errorf("account %d not found", id)
			}
			return struct{}{}, err
		}
		var hasChildren bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM finance_accounts.accounts WHERE parent_id = $1)`, id).Scan(&hasChildren); err != nil {
			return struct{}{}, err
		}
		if hasChildren {
			return struct{}{}, errors.New("accounts with child accounts cannot be deleted")
		}
		if _, err := tx.Exec(ctx, `DELETE FROM finance_accounts.accounts WHERE id = $1`, id); err != nil {
			return struct{}{}, errors.New(friendlyDBError(err))
		}
		return struct{}{}, nil
	})
	return err
}

func getAccountingPreferences(ctx context.Context, app *core.App, pool *pgxpool.Pool) (AccountingPreferencesInfo, error) {
	var out AccountingPreferencesInfo
	err := pool.QueryRow(ctx, `
		SELECT p.default_currency_id, COALESCE(c.name, '')
		FROM finance_accounts.accounting_preferences p
		LEFT JOIN finance_accounts.currencies c ON c.id = p.default_currency_id
		WHERE p.id = 1`).Scan(&out.DefaultCurrencyID, &out.DefaultCurrencyName)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return AccountingPreferencesInfo{}, err
	}
	addons := collectPreferencesAddons(app)
	out.Addons = make(map[string]map[string]any, len(addons))
	for _, addon := range addons {
		if addon.Read == nil {
			continue
		}
		data, err := addon.Read(ctx, app)
		if err != nil {
			return AccountingPreferencesInfo{}, fmt.Errorf("read preferences addon %q: %w", addon.ID, err)
		}
		out.Addons[addon.ID] = data
	}
	return out, nil
}

func updateAccountingPreferences(ctx context.Context, app *core.App, pool *pgxpool.Pool, update AccountingPreferencesUpdate) (AccountingPreferencesInfo, error) {
	if update.SetDefaultCurrencyID && update.DefaultCurrencyID != nil && *update.DefaultCurrencyID <= 0 {
		return AccountingPreferencesInfo{}, errors.New("default_currency_id must be a positive integer")
	}
	addons := collectPreferencesAddons(app)
	addonByID := make(map[string]PreferencesAddon, len(addons))
	editableIDs := make([]string, 0, len(addons))
	for _, addon := range addons {
		addonByID[addon.ID] = addon
		if addon.Apply != nil {
			editableIDs = append(editableIDs, addon.ID)
		}
	}
	slices.Sort(editableIDs)
	addonIDs := make([]string, 0, len(update.Addons))
	for id := range update.Addons {
		addon, ok := addonByID[id]
		if !ok || addon.Apply == nil {
			return AccountingPreferencesInfo{}, fmt.Errorf("unknown or non-editable preferences addon %q (available: %s)", id, strings.Join(editableIDs, ", "))
		}
		addonIDs = append(addonIDs, id)
	}
	slices.Sort(addonIDs)

	_, err := withTx(ctx, pool, func(tx pgx.Tx) (struct{}, error) {
		if update.SetDefaultCurrencyID {
			var curArg any
			if update.DefaultCurrencyID != nil {
				curArg = *update.DefaultCurrencyID
			}
			if _, err := tx.Exec(ctx, `
				INSERT INTO finance_accounts.accounting_preferences (id, created_at, updated_at, default_currency_id)
				VALUES (1, now(), now(), $1)
				ON CONFLICT (id) DO UPDATE SET updated_at = now(), default_currency_id = EXCLUDED.default_currency_id`, curArg); err != nil {
				return struct{}{}, errors.New(friendlyDBError(err))
			}
		}
		for _, id := range addonIDs {
			addon := addonByID[id]
			if err := addon.Apply(ctx, tx, update.Addons[id]); err != nil {
				return struct{}{}, fmt.Errorf("%s: %w", id, err)
			}
		}
		return struct{}{}, nil
	})
	if err != nil {
		return AccountingPreferencesInfo{}, err
	}
	return getAccountingPreferences(ctx, app, pool)
}
