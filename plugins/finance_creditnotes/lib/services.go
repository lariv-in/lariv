package lib

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lariv-in/lariv/core"
	financeaccounts "github.com/lariv-in/lariv/plugins/finance_accounts/lib"
	financecommon "github.com/lariv-in/lariv/plugins/finance_common/lib"
)

// installServices publishes finance_creditnotes.services.create_credit_note on the app bus.
// Creation uses a two-step source doc link (placeholder id=0 before inserting the credit note,
// then update_source_doc_id with the new credit note ID) so the journal entry and credit note
// cross-reference each other inside the caller's transaction.
func installServices(app *core.App) {
	app.SetItem(CreateCreditNoteFunc(func(ctx context.Context, tx pgx.Tx, in CreateCreditNoteInput) (int64, string, error) {
		createSD, ok := app.GetItem[financeaccounts.CreateSourceDocFunc]("finance_accounts", "services", "create_source_doc")
		if !ok || createSD == nil {
			return 0, "", errors.New("finance_accounts.services.create_source_doc not available")
		}
		revJE, ok := app.GetItem[financeaccounts.CreateReversingJournalEntryFunc]("finance_accounts", "services", "create_reversing_journal_entry")
		if !ok || revJE == nil {
			return 0, "", errors.New("finance_accounts.services.create_reversing_journal_entry not available")
		}
		updateSD, ok := app.GetItem[financeaccounts.UpdateSourceDocIDFunc]("finance_accounts", "services", "update_source_doc_id")
		if !ok || updateSD == nil {
			return 0, "", errors.New("finance_accounts.services.update_source_doc_id not available")
		}

		sdID, err := createSD(ctx, tx, CreditNoteSourceDocType, 0)
		if err != nil {
			return 0, "", err
		}
		jeID, err := revJE(ctx, tx, in.Datetime, sdID, in.ReversedJournalEntryID, in.OverrideLines)
		if err != nil {
			return 0, "", err
		}

		var fmtStr string
		if err := tx.QueryRow(ctx, `SELECT COALESCE(NULLIF(credit_note_number_format, ''), $1) FROM finance_creditnotes.credit_note_preferences WHERE id = 1`, defaultCreditNoteNumFmt).Scan(&fmtStr); err != nil {
			if !errors.Is(err, pgx.ErrNoRows) {
				return 0, "", err
			}
			fmtStr = defaultCreditNoteNumFmt
		}
		var seq int64
		if err := tx.QueryRow(ctx, `SELECT nextval('finance_creditnotes.credit_note_number_seq')`).Scan(&seq); err != nil {
			return 0, "", err
		}
		num, err := financecommon.RenderNumberTemplate(fmtStr, financecommon.NewNumberTemplateData(seq, in.Datetime, "CN"))
		if err != nil {
			return 0, "", err
		}

		var reasonArg, origNumArg, origDateArg any
		if strings.TrimSpace(in.Reason) != "" {
			reasonArg = strings.TrimSpace(in.Reason)
		}
		if strings.TrimSpace(in.OriginalNoteNumber) != "" {
			origNumArg = strings.TrimSpace(in.OriginalNoteNumber)
		}
		if in.OriginalNoteDate != nil {
			origDateArg = *in.OriginalNoteDate
		}
		var cnID int64
		if err := tx.QueryRow(ctx, `
			INSERT INTO finance_creditnotes.credit_notes (
				created_at, updated_at, datetime, reason, credit_note_number,
				original_note_number, original_note_date, journal_entry_id, reversed_journal_entry_id
			) VALUES (now(), now(), $1, $2, $3, $4, $5, $6, $7) RETURNING id`,
			in.Datetime, reasonArg, num, origNumArg, origDateArg, jeID, in.ReversedJournalEntryID,
		).Scan(&cnID); err != nil {
			return 0, "", err
		}
		if err := updateSD(ctx, tx, sdID, cnID); err != nil {
			return 0, "", err
		}
		return cnID, num, nil
	}), busNamespace, "services", "create_credit_note")
}

// poolFromBus retrieves the shared PostgreSQL pool stored at db.pg.
func poolFromBus(app *core.App) (*pgxpool.Pool, error) {
	pool, ok := app.GetItem[*pgxpool.Pool]("db", "pg")
	if !ok || pool == nil {
		return nil, errors.New("db.pg not found in the app bus; is lariv.pgdb installed?")
	}
	return pool, nil
}
