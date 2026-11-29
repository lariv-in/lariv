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
		Name:    "create_finance_purchases",
		Version: 1,
		Up:      createFinancePurchasesUp,
		Down:    createFinancePurchasesDown,
	})
	return nil
}

func createFinancePurchasesUp(ctx context.Context, tx pgx.Tx) error {
	statements := []string{
		`CREATE EXTENSION IF NOT EXISTS pg_trgm WITH SCHEMA public`,
		`CREATE SEQUENCE IF NOT EXISTS purchase_number_seq`,
		`CREATE TABLE purchase_vendors (
			id bigserial PRIMARY KEY,
			created_at timestamptz,
			updated_at timestamptz,
			is_individual boolean NOT NULL,
			company_id bigint REFERENCES companies.companies(id) ON UPDATE CASCADE ON DELETE RESTRICT,
			individual_id bigint REFERENCES contacts.contacts(id) ON UPDATE CASCADE ON DELETE RESTRICT,
			CONSTRAINT ck_purchase_vendors_party CHECK (
				(is_individual AND individual_id IS NOT NULL AND company_id IS NULL)
				OR (NOT is_individual AND company_id IS NOT NULL AND individual_id IS NULL)
			)
		)`,
		`CREATE UNIQUE INDEX ux_purchase_vendors_company ON purchase_vendors (company_id) WHERE NOT is_individual`,
		`CREATE UNIQUE INDEX ux_purchase_vendors_individual ON purchase_vendors (individual_id) WHERE is_individual`,
		`CREATE TABLE draft_purchase_payment_terms (
			id bigserial PRIMARY KEY,
			created_at timestamptz,
			updated_at timestamptz
		)`,
		`CREATE TABLE draft_purchase_payment_term_lines (
			id bigserial PRIMARY KEY,
			created_at timestamptz,
			updated_at timestamptz,
			draft_payment_term_id bigint NOT NULL REFERENCES draft_purchase_payment_terms(id) ON UPDATE CASCADE ON DELETE CASCADE,
			line_order integer NOT NULL,
			date_kind varchar(32) NOT NULL,
			due_date date,
			due_duration bigint,
			amount_kind varchar(32) NOT NULL,
			amount numeric(19,6),
			amount_percentage numeric(19,6)
		)`,
		`CREATE TABLE posted_purchase_payment_terms (
			id bigserial PRIMARY KEY,
			created_at timestamptz,
			updated_at timestamptz
		)`,
		`CREATE TABLE posted_purchase_payment_term_lines (
			id bigserial PRIMARY KEY,
			created_at timestamptz,
			updated_at timestamptz,
			posted_payment_term_id bigint NOT NULL REFERENCES posted_purchase_payment_terms(id) ON UPDATE CASCADE ON DELETE CASCADE,
			line_order integer NOT NULL,
			due_date date NOT NULL,
			amount numeric(19,6) NOT NULL
		)`,
		`CREATE TABLE draft_purchases (
			id bigserial PRIMARY KEY,
			created_at timestamptz,
			updated_at timestamptz,
			number text COLLATE public.natural_sort,
			reference text,
			payment_reference text,
			bank_account_id bigint REFERENCES bank_accounts.bank_accounts(id) ON UPDATE CASCADE ON DELETE SET NULL,
			remarks text,
			datetime timestamptz NOT NULL,
			delivery_date date,
			vendor_id bigint NOT NULL REFERENCES purchase_vendors(id) ON UPDATE CASCADE ON DELETE RESTRICT,
			draft_payment_term_id bigint UNIQUE REFERENCES draft_purchase_payment_terms(id) ON UPDATE CASCADE ON DELETE SET NULL
		)`,
		`CREATE INDEX idx_draft_purchases_vendor_id ON draft_purchases (vendor_id)`,
		`CREATE INDEX draft_purchases_number_trgm_idx ON draft_purchases USING gin (lower(number) public.gin_trgm_ops)`,
		`CREATE INDEX draft_purchases_reference_trgm_idx ON draft_purchases USING gin (lower(reference) public.gin_trgm_ops)`,
		`CREATE TABLE draft_purchase_lines (
			id bigserial PRIMARY KEY,
			created_at timestamptz,
			updated_at timestamptz,
			draft_purchase_id bigint NOT NULL REFERENCES draft_purchases(id) ON UPDATE CASCADE ON DELETE CASCADE,
			product_id bigint NOT NULL REFERENCES finance_products.products(id) ON UPDATE CASCADE ON DELETE RESTRICT,
			rate numeric(19,6) NOT NULL,
			quantity numeric(19,6) NOT NULL,
			variable_values text NOT NULL DEFAULT '{}',
			pre_tax_amount numeric(19,6) NOT NULL,
			remarks text
		)`,
		`CREATE TABLE draft_purchase_taxes (
			draft_purchase_id bigint NOT NULL REFERENCES draft_purchases(id) ON UPDATE CASCADE ON DELETE CASCADE,
			tax_id bigint NOT NULL REFERENCES finance_taxes.taxes(id) ON UPDATE CASCADE ON DELETE RESTRICT,
			PRIMARY KEY (draft_purchase_id, tax_id)
		)`,
		`CREATE TABLE draft_purchase_line_taxes (
			draft_purchase_line_id bigint NOT NULL REFERENCES draft_purchase_lines(id) ON UPDATE CASCADE ON DELETE CASCADE,
			tax_id bigint NOT NULL REFERENCES finance_taxes.taxes(id) ON UPDATE CASCADE ON DELETE RESTRICT,
			PRIMARY KEY (draft_purchase_line_id, tax_id)
		)`,
		`CREATE TABLE posted_purchases (
			id bigserial PRIMARY KEY,
			created_at timestamptz,
			updated_at timestamptz,
			draft_purchase_id bigint NOT NULL UNIQUE REFERENCES draft_purchases(id) ON UPDATE CASCADE ON DELETE RESTRICT,
			posted_at timestamptz,
			number text COLLATE public.natural_sort NOT NULL UNIQUE,
			reference text,
			payment_reference text,
			bank_account_id bigint REFERENCES bank_accounts.bank_accounts(id) ON UPDATE CASCADE ON DELETE SET NULL,
			remarks text,
			journal_id bigint NOT NULL REFERENCES finance_accounts.journals(id) ON UPDATE CASCADE ON DELETE RESTRICT,
			datetime timestamptz NOT NULL,
			delivery_date date,
			vendor_id bigint NOT NULL REFERENCES purchase_vendors(id) ON UPDATE CASCADE ON DELETE RESTRICT,
			journal_entry_id bigint NOT NULL REFERENCES finance_accounts.journal_entries(id) ON UPDATE CASCADE ON DELETE RESTRICT,
			posted_payment_term_id bigint UNIQUE REFERENCES posted_purchase_payment_terms(id) ON UPDATE CASCADE ON DELETE SET NULL
		)`,
		`CREATE INDEX posted_purchases_number_trgm_idx ON posted_purchases USING gin (lower(number) public.gin_trgm_ops)`,
		`CREATE TABLE posted_purchase_lines (
			id bigserial PRIMARY KEY,
			created_at timestamptz,
			updated_at timestamptz,
			posted_purchase_id bigint NOT NULL REFERENCES posted_purchases(id) ON UPDATE CASCADE ON DELETE CASCADE,
			product_id bigint REFERENCES finance_products.products(id) ON UPDATE CASCADE ON DELETE SET NULL,
			product_name text NOT NULL DEFAULT '',
			rate numeric(19,6) NOT NULL,
			quantity numeric(19,6) NOT NULL,
			variable_values text NOT NULL DEFAULT '{}',
			pre_tax_amount numeric(19,6) NOT NULL,
			remarks text,
			journal_entry_item_id bigint NOT NULL REFERENCES finance_accounts.journal_entry_items(id) ON UPDATE CASCADE ON DELETE RESTRICT
		)`,
		`CREATE TABLE posted_purchase_taxes (
			posted_purchase_id bigint NOT NULL REFERENCES posted_purchases(id) ON UPDATE CASCADE ON DELETE CASCADE,
			tax_id bigint NOT NULL REFERENCES finance_taxes.taxes(id) ON UPDATE CASCADE ON DELETE RESTRICT,
			PRIMARY KEY (posted_purchase_id, tax_id)
		)`,
		`CREATE TABLE posted_purchase_line_taxes (
			posted_purchase_line_id bigint NOT NULL REFERENCES posted_purchase_lines(id) ON UPDATE CASCADE ON DELETE CASCADE,
			tax_id bigint NOT NULL REFERENCES finance_taxes.taxes(id) ON UPDATE CASCADE ON DELETE RESTRICT,
			PRIMARY KEY (posted_purchase_line_id, tax_id)
		)`,
		`CREATE TABLE cancelled_purchases (
			id bigserial PRIMARY KEY,
			created_at timestamptz,
			updated_at timestamptz,
			posted_purchase_id bigint NOT NULL UNIQUE REFERENCES posted_purchases(id) ON UPDATE CASCADE ON DELETE RESTRICT,
			posted_at timestamptz,
			cancelled_at timestamptz,
			number text COLLATE public.natural_sort NOT NULL UNIQUE,
			reference text,
			payment_reference text,
			bank_account_id bigint REFERENCES bank_accounts.bank_accounts(id) ON UPDATE CASCADE ON DELETE SET NULL,
			remarks text,
			journal_id bigint NOT NULL REFERENCES finance_accounts.journals(id) ON UPDATE CASCADE ON DELETE RESTRICT,
			datetime timestamptz NOT NULL,
			delivery_date date,
			vendor_id bigint NOT NULL REFERENCES purchase_vendors(id) ON UPDATE CASCADE ON DELETE RESTRICT,
			reversed_journal_entry_id bigint NOT NULL REFERENCES finance_accounts.journal_entries(id) ON UPDATE CASCADE ON DELETE RESTRICT,
			reason text,
			posted_payment_term_id bigint UNIQUE REFERENCES posted_purchase_payment_terms(id) ON UPDATE CASCADE ON DELETE SET NULL
		)`,
		`CREATE TABLE cancelled_purchase_lines (
			id bigserial PRIMARY KEY,
			created_at timestamptz,
			updated_at timestamptz,
			cancelled_purchase_id bigint NOT NULL REFERENCES cancelled_purchases(id) ON UPDATE CASCADE ON DELETE CASCADE,
			product_id bigint REFERENCES finance_products.products(id) ON UPDATE CASCADE ON DELETE SET NULL,
			product_name text NOT NULL DEFAULT '',
			rate numeric(19,6) NOT NULL,
			quantity numeric(19,6) NOT NULL,
			variable_values text NOT NULL DEFAULT '{}',
			pre_tax_amount numeric(19,6) NOT NULL,
			remarks text,
			journal_entry_item_id bigint NOT NULL REFERENCES finance_accounts.journal_entry_items(id) ON UPDATE CASCADE ON DELETE RESTRICT
		)`,
		`CREATE TABLE cancelled_purchase_taxes (
			cancelled_purchase_id bigint NOT NULL REFERENCES cancelled_purchases(id) ON UPDATE CASCADE ON DELETE CASCADE,
			tax_id bigint NOT NULL REFERENCES finance_taxes.taxes(id) ON UPDATE CASCADE ON DELETE RESTRICT,
			PRIMARY KEY (cancelled_purchase_id, tax_id)
		)`,
		`CREATE TABLE cancelled_purchase_line_taxes (
			cancelled_purchase_line_id bigint NOT NULL REFERENCES cancelled_purchase_lines(id) ON UPDATE CASCADE ON DELETE CASCADE,
			tax_id bigint NOT NULL REFERENCES finance_taxes.taxes(id) ON UPDATE CASCADE ON DELETE RESTRICT,
			PRIMARY KEY (cancelled_purchase_line_id, tax_id)
		)`,
		`CREATE TABLE purchase_preferences (
			id bigserial PRIMARY KEY,
			created_at timestamptz,
			updated_at timestamptz,
			purchase_number_format text,
			purchase_pdf_template text,
			company_name text,
			company_address text,
			company_phone text,
			default_bank_account_id bigint REFERENCES bank_accounts.bank_accounts(id) ON UPDATE CASCADE ON DELETE SET NULL
		)`,
		`INSERT INTO purchase_preferences (id, created_at, updated_at, purchase_number_format)
		 VALUES (1, now(), now(), 'PUR/{{FISCAL_CODE}}/{{POSTED_SEQ}}')
		 ON CONFLICT (id) DO NOTHING`,
		`SELECT setval(pg_get_serial_sequence('purchase_preferences', 'id'), GREATEST((SELECT COALESCE(MAX(id), 1) FROM purchase_preferences), 1))`,
	}
	for _, stmt := range statements {
		if _, err := tx.Exec(ctx, stmt); err != nil {
			return err
		}
	}
	return nil
}

func createFinancePurchasesDown(ctx context.Context, tx pgx.Tx) error {
	statements := []string{
		`DROP TABLE IF EXISTS purchase_preferences CASCADE`,
		`DROP TABLE IF EXISTS cancelled_purchase_line_taxes CASCADE`,
		`DROP TABLE IF EXISTS cancelled_purchase_taxes CASCADE`,
		`DROP TABLE IF EXISTS cancelled_purchase_lines CASCADE`,
		`DROP TABLE IF EXISTS cancelled_purchases CASCADE`,
		`DROP TABLE IF EXISTS posted_purchase_line_taxes CASCADE`,
		`DROP TABLE IF EXISTS posted_purchase_taxes CASCADE`,
		`DROP TABLE IF EXISTS posted_purchase_lines CASCADE`,
		`DROP TABLE IF EXISTS posted_purchases CASCADE`,
		`DROP TABLE IF EXISTS draft_purchase_line_taxes CASCADE`,
		`DROP TABLE IF EXISTS draft_purchase_taxes CASCADE`,
		`DROP TABLE IF EXISTS draft_purchase_lines CASCADE`,
		`DROP TABLE IF EXISTS draft_purchases CASCADE`,
		`DROP TABLE IF EXISTS posted_purchase_payment_term_lines CASCADE`,
		`DROP TABLE IF EXISTS posted_purchase_payment_terms CASCADE`,
		`DROP TABLE IF EXISTS draft_purchase_payment_term_lines CASCADE`,
		`DROP TABLE IF EXISTS draft_purchase_payment_terms CASCADE`,
		`DROP TABLE IF EXISTS purchase_vendors CASCADE`,
		`DROP SEQUENCE IF EXISTS purchase_number_seq`,
	}
	for _, stmt := range statements {
		if _, err := tx.Exec(ctx, stmt); err != nil {
			return err
		}
	}
	return nil
}
