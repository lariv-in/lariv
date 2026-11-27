package lib

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/lariv-in/lariv/core"
	migration "github.com/lariv-in/lariv/plugins/migration/lib"
)

func installMigration(app *core.App) error {
	registry, ok := app.GetItem[*migration.Registry]("migrations")
	if !ok || registry == nil {
		return errors.New("migrations not found in the app bus; is lariv.migration installed?")
	}
	registry.Add(busNamespace, migration.Migration{
		Name:    "create_finance_taxes",
		Version: 1,
		Up:      createFinanceTaxesUp,
		Down:    createFinanceTaxesDown,
	})
	return nil
}

func createFinanceTaxesUp(ctx context.Context, tx pgx.Tx) error {
	statements := []string{
		`CREATE EXTENSION IF NOT EXISTS pg_trgm WITH SCHEMA public`,
		`CREATE TYPE tax_kind AS ENUM ('levied', 'withholding')`,
		`CREATE TABLE taxes (
			id bigserial PRIMARY KEY,
			created_at timestamptz,
			updated_at timestamptz,
			name text NOT NULL UNIQUE,
			percentage numeric(19,6) NOT NULL,
			tax_type tax_kind NOT NULL DEFAULT 'levied'
		)`,
		`CREATE INDEX taxes_name_trgm_idx ON taxes USING gin (lower(name) public.gin_trgm_ops)`,
		`CREATE TABLE tax_journal_entry_item_templates (
			id bigserial PRIMARY KEY,
			created_at timestamptz,
			updated_at timestamptz,
			tax_id bigint NOT NULL REFERENCES taxes(id) ON UPDATE CASCADE ON DELETE CASCADE,
			journal_id bigint NOT NULL REFERENCES finance_accounts.journals(id) ON UPDATE CASCADE ON DELETE RESTRICT,
			account_id bigint NOT NULL REFERENCES finance_accounts.accounts(id) ON UPDATE CASCADE ON DELETE RESTRICT,
			formula text NOT NULL
		)`,
		`CREATE INDEX idx_tax_journal_entry_item_templates_tax_id ON tax_journal_entry_item_templates (tax_id)`,
		`CREATE TABLE tax_preferences (
			id bigserial PRIMARY KEY,
			created_at timestamptz,
			updated_at timestamptz
		)`,
		`CREATE TABLE tax_preference_journal_items (
			id bigserial PRIMARY KEY,
			created_at timestamptz,
			updated_at timestamptz,
			tax_preferences_id bigint NOT NULL REFERENCES tax_preferences(id) ON UPDATE CASCADE ON DELETE CASCADE,
			journal_id bigint NOT NULL REFERENCES finance_accounts.journals(id) ON UPDATE CASCADE ON DELETE RESTRICT,
			account_id bigint NOT NULL REFERENCES finance_accounts.accounts(id) ON UPDATE CASCADE ON DELETE RESTRICT,
			formula text NOT NULL
		)`,
		`INSERT INTO taxes (created_at, updated_at, name, percentage, tax_type)
		 VALUES (now(), now(), 'Service Tax', 18, 'levied'::tax_kind)
		 ON CONFLICT (name) DO NOTHING`,
		`INSERT INTO tax_preferences (id, created_at, updated_at) VALUES (1, now(), now()) ON CONFLICT (id) DO NOTHING`,
		`SELECT setval(pg_get_serial_sequence('tax_preferences', 'id'), GREATEST((SELECT COALESCE(MAX(id), 1) FROM tax_preferences), 1))`,
	}
	for _, stmt := range statements {
		if _, err := tx.Exec(ctx, stmt); err != nil {
			return err
		}
	}
	return nil
}

func createFinanceTaxesDown(ctx context.Context, tx pgx.Tx) error {
	statements := []string{
		`DROP TABLE IF EXISTS tax_preference_journal_items CASCADE`,
		`DROP TABLE IF EXISTS tax_preferences CASCADE`,
		`DROP TABLE IF EXISTS tax_journal_entry_item_templates CASCADE`,
		`DROP TABLE IF EXISTS taxes CASCADE`,
		`DROP TYPE IF EXISTS tax_kind CASCADE`,
	}
	for _, stmt := range statements {
		if _, err := tx.Exec(ctx, stmt); err != nil {
			return err
		}
	}
	return nil
}
