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
		Name:    "create_finance_products",
		Version: 1,
		Up:      createFinanceProductsUp,
		Down:    createFinanceProductsDown,
	})
	return nil
}

func createFinanceProductsUp(ctx context.Context, tx pgx.Tx) error {
	statements := []string{
		`CREATE EXTENSION IF NOT EXISTS pg_trgm WITH SCHEMA public`,
		`CREATE TYPE product_kind AS ENUM ('Goods', 'Services')`,
		`CREATE TABLE products (
			id bigserial PRIMARY KEY,
			created_at timestamptz,
			updated_at timestamptz,
			product_kind product_kind NOT NULL DEFAULT 'Goods',
			remarks text,
			name text NOT NULL,
			hsn_code bigint,
			variables text NOT NULL DEFAULT '{}',
			sales_price_formula text NOT NULL DEFAULT ''
		)`,
		`CREATE INDEX products_name_trgm_idx ON products USING gin (lower(name) public.gin_trgm_ops)`,
		`CREATE TABLE product_taxes (
			product_id bigint NOT NULL REFERENCES products(id) ON UPDATE CASCADE ON DELETE CASCADE,
			tax_id bigint NOT NULL REFERENCES finance_taxes.taxes(id) ON UPDATE CASCADE ON DELETE RESTRICT,
			PRIMARY KEY (product_id, tax_id)
		)`,
		`CREATE TABLE product_journal_entry_item_templates (
			id bigserial PRIMARY KEY,
			created_at timestamptz,
			updated_at timestamptz,
			product_id bigint NOT NULL REFERENCES products(id) ON UPDATE CASCADE ON DELETE CASCADE,
			journal_id bigint NOT NULL REFERENCES finance_accounts.journals(id) ON UPDATE CASCADE ON DELETE RESTRICT,
			account_id bigint NOT NULL REFERENCES finance_accounts.accounts(id) ON UPDATE CASCADE ON DELETE RESTRICT,
			formula text NOT NULL
		)`,
		`CREATE INDEX idx_product_journal_templates_product_id ON product_journal_entry_item_templates (product_id)`,
		`CREATE TABLE product_preferences (
			id bigserial PRIMARY KEY,
			created_at timestamptz,
			updated_at timestamptz
		)`,
		`CREATE TABLE product_preferences_taxes (
			product_preferences_id bigint NOT NULL REFERENCES product_preferences(id) ON UPDATE CASCADE ON DELETE CASCADE,
			tax_id bigint NOT NULL REFERENCES finance_taxes.taxes(id) ON UPDATE CASCADE ON DELETE CASCADE,
			PRIMARY KEY (product_preferences_id, tax_id)
		)`,
		`CREATE TABLE product_preference_journal_items (
			id bigserial PRIMARY KEY,
			created_at timestamptz,
			updated_at timestamptz,
			product_preferences_id bigint NOT NULL REFERENCES product_preferences(id) ON UPDATE CASCADE ON DELETE CASCADE,
			journal_id bigint NOT NULL REFERENCES finance_accounts.journals(id) ON UPDATE CASCADE ON DELETE RESTRICT,
			account_id bigint NOT NULL REFERENCES finance_accounts.accounts(id) ON UPDATE CASCADE ON DELETE RESTRICT,
			formula text NOT NULL
		)`,
		`INSERT INTO product_preferences (id, created_at, updated_at) VALUES (1, now(), now()) ON CONFLICT (id) DO NOTHING`,
		`SELECT setval(pg_get_serial_sequence('product_preferences', 'id'), GREATEST((SELECT COALESCE(MAX(id), 1) FROM product_preferences), 1))`,
	}
	for _, stmt := range statements {
		if _, err := tx.Exec(ctx, stmt); err != nil {
			return err
		}
	}
	return nil
}

func createFinanceProductsDown(ctx context.Context, tx pgx.Tx) error {
	statements := []string{
		`DROP TABLE IF EXISTS product_preference_journal_items CASCADE`,
		`DROP TABLE IF EXISTS product_preferences_taxes CASCADE`,
		`DROP TABLE IF EXISTS product_preferences CASCADE`,
		`DROP TABLE IF EXISTS product_journal_entry_item_templates CASCADE`,
		`DROP TABLE IF EXISTS product_taxes CASCADE`,
		`DROP TABLE IF EXISTS products CASCADE`,
		`DROP TYPE IF EXISTS product_kind CASCADE`,
	}
	for _, stmt := range statements {
		if _, err := tx.Exec(ctx, stmt); err != nil {
			return err
		}
	}
	return nil
}
