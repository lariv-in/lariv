package lib

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/lariv-in/lariv/core"
	migration "github.com/lariv-in/lariv/plugins/migration/lib"
)

// installMigration registers schema migration v1 (create_finance_creditnotes) on the app migration registry.
func installMigration(app *core.App) error {
	registry, ok := app.GetItem[*migration.Registry]("migrations")
	if !ok || registry == nil {
		return errors.New("migrations not found in the app bus; is lariv.migration installed?")
	}
	registry.Add(busNamespace, migration.Migration{
		Name:    "create_finance_creditnotes",
		Version: 1,
		Up:      createFinanceCreditnotesUp,
		Down:    createFinanceCreditnotesDown,
	})
	return nil
}

func createFinanceCreditnotesUp(ctx context.Context, tx pgx.Tx) error {
	statements := []string{
		`CREATE SEQUENCE IF NOT EXISTS credit_note_number_seq`,
		`CREATE TABLE credit_notes (
			id bigserial PRIMARY KEY,
			created_at timestamptz,
			updated_at timestamptz,
			datetime timestamptz NOT NULL,
			reason text,
			credit_note_number text COLLATE public.natural_sort NOT NULL UNIQUE,
			original_note_number text COLLATE public.natural_sort,
			original_note_date date,
			journal_entry_id bigint NOT NULL REFERENCES finance_accounts.journal_entries(id) ON UPDATE CASCADE ON DELETE RESTRICT,
			reversed_journal_entry_id bigint NOT NULL REFERENCES finance_accounts.journal_entries(id) ON UPDATE CASCADE ON DELETE RESTRICT
		)`,
		`CREATE INDEX idx_credit_notes_journal_entry_id ON credit_notes (journal_entry_id)`,
		`CREATE INDEX idx_credit_notes_reversed_journal_entry_id ON credit_notes (reversed_journal_entry_id)`,
		`CREATE TABLE credit_note_preferences (
			id bigserial PRIMARY KEY,
			created_at timestamptz,
			updated_at timestamptz,
			credit_note_number_format text
		)`,
		`INSERT INTO credit_note_preferences (id, created_at, updated_at, credit_note_number_format)
		 VALUES (1, now(), now(), 'CN/{{FISCAL_CODE}}/{{POSTED_SEQ}}')
		 ON CONFLICT (id) DO NOTHING`,
		`SELECT setval(pg_get_serial_sequence('credit_note_preferences', 'id'), GREATEST((SELECT COALESCE(MAX(id), 1) FROM credit_note_preferences), 1))`,
	}
	for _, stmt := range statements {
		if _, err := tx.Exec(ctx, stmt); err != nil {
			return err
		}
	}
	return nil
}

func createFinanceCreditnotesDown(ctx context.Context, tx pgx.Tx) error {
	statements := []string{
		`DROP TABLE IF EXISTS credit_note_preferences CASCADE`,
		`DROP TABLE IF EXISTS credit_notes CASCADE`,
		`DROP SEQUENCE IF EXISTS credit_note_number_seq`,
	}
	for _, stmt := range statements {
		if _, err := tx.Exec(ctx, stmt); err != nil {
			return err
		}
	}
	return nil
}
