package lib

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	financeaccounts "github.com/lariv-in/lariv/plugins/finance_accounts/lib"
)

// generateCreditNoteJournalEntryItems recomputes the reversing entry of a credit note: the
// current items of the entry it reverses, negated. The credit note keeps its own datetime.
// Because OverrideLines are not persisted on credit_notes, regeneration always reverses the
// live lines of reversed_journal_entry_id.
func generateCreditNoteJournalEntryItems(ctx context.Context, tx pgx.Tx, creditNoteID int64) (financeaccounts.GeneratedJournalEntry, error) {
	var reversedEntryID int64
	var dt time.Time
	if err := tx.QueryRow(ctx, `SELECT reversed_journal_entry_id, datetime FROM finance_creditnotes.credit_notes WHERE id = $1`, creditNoteID).Scan(&reversedEntryID, &dt); err != nil {
		return financeaccounts.GeneratedJournalEntry{}, err
	}
	lines, err := financeaccounts.ReversedJournalLines(ctx, tx, reversedEntryID)
	if err != nil {
		return financeaccounts.GeneratedJournalEntry{}, err
	}
	return financeaccounts.GeneratedJournalEntry{Datetime: dt, Lines: lines}, nil
}
