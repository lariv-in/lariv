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
		Name:    "create_finance_accounts",
		Version: 1,
		Up:      createFinanceAccountsUp,
		Down:    createFinanceAccountsDown,
	})
	return nil
}

func createFinanceAccountsUp(ctx context.Context, tx pgx.Tx) error {
	statements := []string{
		`CREATE EXTENSION IF NOT EXISTS pg_trgm WITH SCHEMA public`,
		`CREATE TYPE balance_type AS ENUM ('Credit', 'Debit')`,
		`CREATE TABLE accounts (
			id bigserial PRIMARY KEY,
			created_at timestamptz,
			updated_at timestamptz,
			name text NOT NULL,
			code integer NOT NULL UNIQUE,
			is_group boolean NOT NULL DEFAULT false,
			balance_type balance_type NOT NULL,
			parent_id bigint REFERENCES accounts(id) ON UPDATE CASCADE ON DELETE SET NULL
		)`,
		`CREATE INDEX idx_accounts_parent_id ON accounts (parent_id)`,
		`CREATE INDEX accounts_name_trgm_idx ON accounts USING gin (lower(name) public.gin_trgm_ops)`,
		`CREATE TABLE currencies (
			id bigserial PRIMARY KEY,
			created_at timestamptz,
			updated_at timestamptz,
			code integer NOT NULL UNIQUE,
			name text NOT NULL,
			symbol text NOT NULL DEFAULT '',
			minor_unit integer NOT NULL
		)`,
		`CREATE INDEX currencies_name_trgm_idx ON currencies USING gin (lower(name) public.gin_trgm_ops)`,
		`CREATE TABLE journals (
			id bigserial PRIMARY KEY,
			created_at timestamptz,
			updated_at timestamptz,
			name text NOT NULL,
			is_active boolean NOT NULL DEFAULT true,
			is_mutable boolean NOT NULL DEFAULT false,
			currency_id bigint NOT NULL REFERENCES currencies(id) ON UPDATE CASCADE ON DELETE RESTRICT
		)`,
		`CREATE INDEX idx_journals_currency_id ON journals (currency_id)`,
		`CREATE TABLE source_docs (
			id bigserial PRIMARY KEY,
			created_at timestamptz,
			updated_at timestamptz,
			source_doc_type text NOT NULL,
			source_doc_id bigint NOT NULL
		)`,
		`CREATE INDEX idx_source_docs_type_id ON source_docs (source_doc_type, source_doc_id)`,
		`CREATE TABLE journal_entries (
			id bigserial PRIMARY KEY,
			created_at timestamptz,
			updated_at timestamptz,
			datetime timestamptz NOT NULL,
			source_doc_id bigint NOT NULL REFERENCES source_docs(id) ON UPDATE CASCADE ON DELETE RESTRICT,
			journal_id bigint NOT NULL REFERENCES journals(id) ON UPDATE CASCADE ON DELETE RESTRICT
		)`,
		`CREATE INDEX idx_journal_entries_source_doc_id ON journal_entries (source_doc_id)`,
		`CREATE INDEX idx_journal_entries_journal_id ON journal_entries (journal_id)`,
		`CREATE TABLE journal_entry_items (
			id bigserial PRIMARY KEY,
			created_at timestamptz,
			updated_at timestamptz,
			datetime timestamptz NOT NULL,
			account_id bigint NOT NULL REFERENCES accounts(id) ON UPDATE CASCADE ON DELETE RESTRICT,
			amount numeric(19,6) NOT NULL,
			journal_entry_id bigint NOT NULL REFERENCES journal_entries(id) ON UPDATE CASCADE ON DELETE RESTRICT
		)`,
		`CREATE INDEX idx_journal_entry_items_account_id ON journal_entry_items (account_id)`,
		`CREATE INDEX idx_journal_entry_items_journal_entry_id ON journal_entry_items (journal_entry_id)`,
		`CREATE TABLE accounting_preferences (
			id bigserial PRIMARY KEY,
			created_at timestamptz,
			updated_at timestamptz,
			default_currency_id bigint REFERENCES currencies(id) ON UPDATE CASCADE ON DELETE RESTRICT
		)`,
		`CREATE TABLE custom_source_docs (
			id bigserial PRIMARY KEY,
			created_at timestamptz,
			updated_at timestamptz,
			title text NOT NULL,
			content text NOT NULL DEFAULT '',
			created_by_id bigint NOT NULL REFERENCES users.users(id) ON UPDATE CASCADE ON DELETE RESTRICT,
			journal_entry_id bigint NOT NULL UNIQUE REFERENCES journal_entries(id) ON UPDATE CASCADE ON DELETE RESTRICT,
			attached_vnode_id bigint REFERENCES filesystem.filesystem_nodes(id) ON UPDATE CASCADE ON DELETE SET NULL
		)`,
		`CREATE INDEX idx_custom_source_docs_created_by_id ON custom_source_docs (created_by_id)`,
		`CREATE INDEX idx_custom_source_docs_attached_vnode_id ON custom_source_docs (attached_vnode_id)`,
		`CREATE TABLE custom_source_doc_templates (
			id bigserial PRIMARY KEY,
			created_at timestamptz,
			updated_at timestamptz,
			name text NOT NULL,
			remarks text,
			variables text NOT NULL DEFAULT '{}',
			attached_vnode_id bigint REFERENCES filesystem.filesystem_nodes(id) ON UPDATE CASCADE ON DELETE SET NULL
		)`,
		`CREATE INDEX idx_custom_source_doc_templates_attached_vnode_id ON custom_source_doc_templates (attached_vnode_id)`,
		`CREATE TABLE custom_source_doc_journal_entry_item_templates (
			id bigserial PRIMARY KEY,
			created_at timestamptz,
			updated_at timestamptz,
			custom_source_doc_template_id bigint NOT NULL REFERENCES custom_source_doc_templates(id) ON UPDATE CASCADE ON DELETE CASCADE,
			account_id bigint NOT NULL REFERENCES accounts(id) ON UPDATE CASCADE ON DELETE RESTRICT,
			formula text NOT NULL
		)`,
		`CREATE INDEX idx_csd_journal_item_templates_template_id ON custom_source_doc_journal_entry_item_templates (custom_source_doc_template_id)`,
		`CREATE INDEX idx_csd_journal_item_templates_account_id ON custom_source_doc_journal_entry_item_templates (account_id)`,
	}
	for _, stmt := range statements {
		if _, err := tx.Exec(ctx, stmt); err != nil {
			return err
		}
	}
	if err := seedChartOfAccounts(ctx, tx); err != nil {
		return err
	}
	if err := seedCurrencies(ctx, tx); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `INSERT INTO accounting_preferences (id, created_at, updated_at) VALUES (1, now(), now()) ON CONFLICT (id) DO NOTHING`)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `SELECT setval(pg_get_serial_sequence('accounting_preferences', 'id'), GREATEST((SELECT COALESCE(MAX(id), 1) FROM accounting_preferences), 1))`)
	return err
}

func createFinanceAccountsDown(ctx context.Context, tx pgx.Tx) error {
	statements := []string{
		`DROP TABLE IF EXISTS custom_source_doc_journal_entry_item_templates CASCADE`,
		`DROP TABLE IF EXISTS custom_source_doc_templates CASCADE`,
		`DROP TABLE IF EXISTS custom_source_docs CASCADE`,
		`DROP TABLE IF EXISTS accounting_preferences CASCADE`,
		`DROP TABLE IF EXISTS journal_entry_items CASCADE`,
		`DROP TABLE IF EXISTS journal_entries CASCADE`,
		`DROP TABLE IF EXISTS source_docs CASCADE`,
		`DROP TABLE IF EXISTS journals CASCADE`,
		`DROP TABLE IF EXISTS currencies CASCADE`,
		`DROP TABLE IF EXISTS accounts CASCADE`,
		`DROP TYPE IF EXISTS balance_type CASCADE`,
	}
	for _, stmt := range statements {
		if _, err := tx.Exec(ctx, stmt); err != nil {
			return err
		}
	}
	return nil
}
