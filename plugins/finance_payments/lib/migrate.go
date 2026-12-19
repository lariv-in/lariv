package lib

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/lariv-in/lariv/core"
	migration "github.com/lariv-in/lariv/plugins/migration/lib"
)

// installMigration registers schema migration v1 (create_finance_payments) on the app migration registry.
func installMigration(app *core.App) error {
	registry, ok := app.GetItem[*migration.Registry]("migrations")
	if !ok || registry == nil {
		return errors.New("migrations not found in the app bus; is lariv.migration installed?")
	}
	registry.Add(busNamespace, migration.Migration{
		Name:    "create_finance_payments",
		Version: 1,
		Up:      createFinancePaymentsUp,
		Down:    createFinancePaymentsDown,
	})
	return nil
}

func createFinancePaymentsUp(ctx context.Context, tx pgx.Tx) error {
	statements := []string{
		`CREATE SEQUENCE IF NOT EXISTS payment_number_seq`,
		`CREATE TABLE payments (
			id bigserial PRIMARY KEY,
			created_at timestamptz,
			updated_at timestamptz,
			transacting_party_id bigint NOT NULL REFERENCES transacting_party.transacting_parties(id) ON UPDATE CASCADE ON DELETE RESTRICT,
			amount numeric(19,6) NOT NULL,
			datetime timestamptz NOT NULL,
			number text COLLATE public.natural_sort NOT NULL UNIQUE,
			journal_entry_id bigint NOT NULL REFERENCES finance_accounts.journal_entries(id) ON UPDATE CASCADE ON DELETE RESTRICT
		)`,
		`CREATE INDEX idx_payments_transacting_party_id ON payments (transacting_party_id)`,
		`CREATE TABLE payment_taxes (
			payment_id bigint NOT NULL REFERENCES payments(id) ON UPDATE CASCADE ON DELETE CASCADE,
			tax_id bigint NOT NULL REFERENCES finance_taxes.taxes(id) ON UPDATE CASCADE ON DELETE RESTRICT,
			PRIMARY KEY (payment_id, tax_id)
		)`,
		`CREATE TABLE payment_preferences (
			id bigserial PRIMARY KEY,
			created_at timestamptz,
			updated_at timestamptz,
			payment_number_format text
		)`,
		`CREATE TABLE payment_journal_entry_item_templates (
			id bigserial PRIMARY KEY,
			created_at timestamptz,
			updated_at timestamptz,
			payment_preferences_id bigint NOT NULL REFERENCES payment_preferences(id) ON UPDATE CASCADE ON DELETE CASCADE,
			journal_id bigint NOT NULL REFERENCES finance_accounts.journals(id) ON UPDATE CASCADE ON DELETE RESTRICT,
			account_id bigint NOT NULL REFERENCES finance_accounts.accounts(id) ON UPDATE CASCADE ON DELETE RESTRICT,
			formula text NOT NULL
		)`,
		`INSERT INTO payment_preferences (id, created_at, updated_at, payment_number_format)
		 VALUES (1, now(), now(), 'PAY/{{FISCAL_CODE}}/{{POSTED_SEQ}}')
		 ON CONFLICT (id) DO NOTHING`,
		`SELECT setval(pg_get_serial_sequence('payment_preferences', 'id'), GREATEST((SELECT COALESCE(MAX(id), 1) FROM payment_preferences), 1))`,
	}
	for _, stmt := range statements {
		if _, err := tx.Exec(ctx, stmt); err != nil {
			return err
		}
	}
	return nil
}

func createFinancePaymentsDown(ctx context.Context, tx pgx.Tx) error {
	statements := []string{
		`DROP TABLE IF EXISTS payment_journal_entry_item_templates CASCADE`,
		`DROP TABLE IF EXISTS payment_preferences CASCADE`,
		`DROP TABLE IF EXISTS payment_taxes CASCADE`,
		`DROP TABLE IF EXISTS payments CASCADE`,
		`DROP SEQUENCE IF EXISTS payment_number_seq`,
	}
	for _, stmt := range statements {
		if _, err := tx.Exec(ctx, stmt); err != nil {
			return err
		}
	}
	return nil
}
