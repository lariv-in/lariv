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
		Name:    "create_finance_invoices",
		Version: 1,
		Up:      createFinanceInvoicesUp,
		Down:    createFinanceInvoicesDown,
	})
	registry.Add(busNamespace, migration.Migration{
		Name:    "invoice_preferences_company",
		Version: 2,
		Up:      invoicePreferencesCompanyUp,
		Down:    invoicePreferencesCompanyDown,
	})
	registry.Add(busNamespace, migration.Migration{
		Name:    "invoice_references_jsonb",
		Version: 3,
		Up:      invoiceReferencesJSONBUp,
		Down:    invoiceReferencesJSONBDown,
	})
	registry.Add(busNamespace, migration.Migration{
		Name:    "invoice_eway_to_references",
		Version: 4,
		Up:      invoiceEwayToReferencesUp,
		Down:    invoiceEwayToReferencesDown,
	})
	registry.Add(busNamespace, migration.Migration{
		Name:    "invoice_preferences_default_references",
		Version: 5,
		Up:      invoicePreferencesDefaultReferencesUp,
		Down:    invoicePreferencesDefaultReferencesDown,
	})
	registry.Add(busNamespace, migration.Migration{
		Name:    "invoice_status_enum",
		Version: 6,
		Up:      invoiceStatusEnumUp,
		Down:    invoiceStatusEnumDown,
	})
	registry.Add(busNamespace, migration.Migration{
		Name:    "invoice_preferences_signature",
		Version: 7,
		Up:      invoicePreferencesSignatureUp,
		Down:    invoicePreferencesSignatureDown,
	})
	registry.Add(busNamespace, migration.Migration{
		Name:    "invoice_partially_paid_status",
		Version: 8,
		Up:      invoicePartiallyPaidStatusUp,
		Down:    invoicePartiallyPaidStatusDown,
	})
	registry.Add(busNamespace, migration.Migration{
		Name:    "drop_invoice_payment_tables",
		Version: 9,
		Up:      dropInvoicePaymentTablesUp,
		Down:    dropInvoicePaymentTablesDown,
	})
	return nil
}

func invoicePreferencesCompanyUp(ctx context.Context, tx pgx.Tx) error {
	statements := []string{
		`ALTER TABLE invoice_preferences ADD COLUMN IF NOT EXISTS company_id bigint REFERENCES companies.companies(id) ON UPDATE CASCADE ON DELETE SET NULL`,
		`CREATE INDEX IF NOT EXISTS idx_invoice_preferences_company_id ON invoice_preferences (company_id)`,
		`ALTER TABLE invoice_preferences DROP COLUMN IF EXISTS default_bank_account_id`,
	}
	for _, stmt := range statements {
		if _, err := tx.Exec(ctx, stmt); err != nil {
			return err
		}
	}
	return nil
}

func invoicePreferencesCompanyDown(ctx context.Context, tx pgx.Tx) error {
	statements := []string{
		`ALTER TABLE invoice_preferences ADD COLUMN IF NOT EXISTS default_bank_account_id bigint REFERENCES bank_accounts.bank_accounts(id) ON UPDATE CASCADE ON DELETE SET NULL`,
		`DROP INDEX IF EXISTS idx_invoice_preferences_company_id`,
		`ALTER TABLE invoice_preferences DROP COLUMN IF EXISTS company_id`,
	}
	for _, stmt := range statements {
		if _, err := tx.Exec(ctx, stmt); err != nil {
			return err
		}
	}
	return nil
}

func invoicePreferencesSignatureUp(ctx context.Context, tx pgx.Tx) error {
	statements := []string{
		`ALTER TABLE invoice_preferences ADD COLUMN IF NOT EXISTS signature_vnode_id bigint REFERENCES filesystem.filesystem_nodes(id) ON UPDATE CASCADE ON DELETE SET NULL`,
		`CREATE INDEX IF NOT EXISTS idx_invoice_preferences_signature_vnode_id ON invoice_preferences (signature_vnode_id)`,
	}
	for _, stmt := range statements {
		if _, err := tx.Exec(ctx, stmt); err != nil {
			return err
		}
	}
	return nil
}

func invoicePreferencesSignatureDown(ctx context.Context, tx pgx.Tx) error {
	statements := []string{
		`DROP INDEX IF EXISTS idx_invoice_preferences_signature_vnode_id`,
		`ALTER TABLE invoice_preferences DROP COLUMN IF EXISTS signature_vnode_id`,
	}
	for _, stmt := range statements {
		if _, err := tx.Exec(ctx, stmt); err != nil {
			return err
		}
	}
	return nil
}

func invoicePreferencesDefaultReferencesUp(ctx context.Context, tx pgx.Tx) error {
	_, err := tx.Exec(ctx, `ALTER TABLE invoice_preferences ADD COLUMN IF NOT EXISTS default_references jsonb NOT NULL DEFAULT '[]'::jsonb`)
	return err
}

func invoicePreferencesDefaultReferencesDown(ctx context.Context, tx pgx.Tx) error {
	_, err := tx.Exec(ctx, `ALTER TABLE invoice_preferences DROP COLUMN IF EXISTS default_references`)
	return err
}

func invoiceStatusEnumUp(ctx context.Context, tx pgx.Tx) error {
	if _, err := tx.Exec(ctx, `DO $$ BEGIN CREATE TYPE invoice_status AS ENUM ('Not Sent', 'Sent', 'Paid'); EXCEPTION WHEN duplicate_object THEN NULL; END $$`); err != nil {
		return err
	}
	for _, table := range []string{"quotation_invoices", "draft_invoices", "posted_invoices", "cancelled_invoices"} {
		if _, err := tx.Exec(ctx, `ALTER TABLE `+table+` ADD COLUMN IF NOT EXISTS status invoice_status NOT NULL DEFAULT 'Not Sent'`); err != nil {
			return err
		}
	}
	return nil
}

func invoiceStatusEnumDown(ctx context.Context, tx pgx.Tx) error {
	for _, table := range []string{"quotation_invoices", "draft_invoices", "posted_invoices", "cancelled_invoices"} {
		if _, err := tx.Exec(ctx, `ALTER TABLE `+table+` DROP COLUMN IF EXISTS status`); err != nil {
			return err
		}
	}
	_, err := tx.Exec(ctx, `DROP TYPE IF EXISTS invoice_status`)
	return err
}

func invoicePartiallyPaidStatusUp(ctx context.Context, tx pgx.Tx) error {
	statements := []string{
		`ALTER TYPE invoice_status ADD VALUE IF NOT EXISTS 'Partially Paid'`,
		`CREATE TABLE IF NOT EXISTS invoice_paid_amounts (
			id bigserial PRIMARY KEY,
			created_at timestamptz NOT NULL DEFAULT now(),
			updated_at timestamptz NOT NULL DEFAULT now(),
			posted_invoice_id bigint NOT NULL REFERENCES posted_invoices(id) ON UPDATE CASCADE ON DELETE CASCADE,
			payment_id bigint NOT NULL REFERENCES finance_payments.payments(id) ON UPDATE CASCADE ON DELETE RESTRICT,
			amount numeric(19,6) NOT NULL CHECK (amount > 0)
		)`,
		`CREATE INDEX IF NOT EXISTS idx_invoice_paid_amounts_posted_invoice_id ON invoice_paid_amounts (posted_invoice_id)`,
		`CREATE INDEX IF NOT EXISTS idx_invoice_paid_amounts_payment_id ON invoice_paid_amounts (payment_id)`,
	}
	for _, stmt := range statements {
		if _, err := tx.Exec(ctx, stmt); err != nil {
			return err
		}
	}
	return nil
}

func invoicePartiallyPaidStatusDown(ctx context.Context, tx pgx.Tx) error {
	_, err := tx.Exec(ctx, `DROP TABLE IF EXISTS invoice_paid_amounts CASCADE`)
	return err
}

func dropInvoicePaymentTablesUp(ctx context.Context, tx pgx.Tx) error {
	statements := []string{
		`DROP TABLE IF EXISTS invoice_paid_amounts CASCADE`,
		`DROP TABLE IF EXISTS paid_invoices CASCADE`,
		`DROP TABLE IF EXISTS partially_paid_invoices CASCADE`,
	}
	for _, stmt := range statements {
		if _, err := tx.Exec(ctx, stmt); err != nil {
			return err
		}
	}
	return nil
}

func dropInvoicePaymentTablesDown(ctx context.Context, tx pgx.Tx) error {
	statements := []string{
		`CREATE TABLE IF NOT EXISTS partially_paid_invoices (
			id bigserial PRIMARY KEY, created_at timestamptz, updated_at timestamptz,
			payment_id bigint NOT NULL UNIQUE REFERENCES finance_payments.payments(id) ON UPDATE CASCADE ON DELETE RESTRICT,
			posted_invoice_id bigint NOT NULL REFERENCES posted_invoices(id) ON UPDATE CASCADE ON DELETE RESTRICT,
			prior_partially_paid_invoice_id bigint REFERENCES partially_paid_invoices(id) ON UPDATE CASCADE ON DELETE RESTRICT
		)`,
		`CREATE TABLE IF NOT EXISTS paid_invoices (
			id bigserial PRIMARY KEY, created_at timestamptz, updated_at timestamptz,
			payment_id bigint NOT NULL UNIQUE REFERENCES finance_payments.payments(id) ON UPDATE CASCADE ON DELETE RESTRICT,
			posted_invoice_id bigint NOT NULL UNIQUE REFERENCES posted_invoices(id) ON UPDATE CASCADE ON DELETE RESTRICT,
			prior_partially_paid_invoice_id bigint REFERENCES partially_paid_invoices(id) ON UPDATE CASCADE ON DELETE RESTRICT
		)`,
		`CREATE TABLE IF NOT EXISTS invoice_paid_amounts (
			id bigserial PRIMARY KEY,
			created_at timestamptz NOT NULL DEFAULT now(),
			updated_at timestamptz NOT NULL DEFAULT now(),
			posted_invoice_id bigint NOT NULL REFERENCES posted_invoices(id) ON UPDATE CASCADE ON DELETE CASCADE,
			payment_id bigint NOT NULL REFERENCES finance_payments.payments(id) ON UPDATE CASCADE ON DELETE RESTRICT,
			amount numeric(19,6) NOT NULL CHECK (amount > 0)
		)`,
		`CREATE INDEX IF NOT EXISTS idx_invoice_paid_amounts_posted_invoice_id ON invoice_paid_amounts (posted_invoice_id)`,
		`CREATE INDEX IF NOT EXISTS idx_invoice_paid_amounts_payment_id ON invoice_paid_amounts (payment_id)`,
	}
	for _, stmt := range statements {
		if _, err := tx.Exec(ctx, stmt); err != nil {
			return err
		}
	}
	return nil
}

func invoiceReferencesJSONBUp(ctx context.Context, tx pgx.Tx) error {
	tables := []string{"quotation_invoices", "draft_invoices", "posted_invoices", "cancelled_invoices"}
	for _, table := range tables {
		statements := []string{
			`ALTER TABLE ` + table + ` ADD COLUMN IF NOT EXISTS "references" jsonb NOT NULL DEFAULT '[]'::jsonb`,
			`UPDATE ` + table + ` SET "references" = jsonb_build_array(jsonb_build_array('Reference', reference)) WHERE NULLIF(BTRIM(reference), '') IS NOT NULL`,
			`ALTER TABLE ` + table + ` DROP COLUMN IF EXISTS reference`,
		}
		for _, stmt := range statements {
			if _, err := tx.Exec(ctx, stmt); err != nil {
				return err
			}
		}
	}
	return nil
}

func invoiceReferencesJSONBDown(ctx context.Context, tx pgx.Tx) error {
	tables := []string{"quotation_invoices", "draft_invoices", "posted_invoices", "cancelled_invoices"}
	for _, table := range tables {
		statements := []string{
			`ALTER TABLE ` + table + ` ADD COLUMN IF NOT EXISTS reference text`,
			`UPDATE ` + table + ` SET reference = NULLIF("references"->0->>1, '') WHERE jsonb_typeof("references") = 'array' AND jsonb_array_length("references") > 0`,
			`ALTER TABLE ` + table + ` DROP COLUMN IF EXISTS "references"`,
		}
		for _, stmt := range statements {
			if _, err := tx.Exec(ctx, stmt); err != nil {
				return err
			}
		}
	}
	return nil
}

func invoiceEwayToReferencesUp(ctx context.Context, tx pgx.Tx) error {
	tables := []string{"quotation_invoices", "draft_invoices", "posted_invoices", "cancelled_invoices"}
	for _, table := range tables {
		statements := []string{
			`UPDATE ` + table + ` SET "references" = "references" || jsonb_build_array(jsonb_build_array('E-Way Bill No.', BTRIM(eway_bill_number))) WHERE NULLIF(BTRIM(eway_bill_number), '') IS NOT NULL`,
			`ALTER TABLE ` + table + ` DROP COLUMN IF EXISTS eway_bill_number`,
		}
		for _, stmt := range statements {
			if _, err := tx.Exec(ctx, stmt); err != nil {
				return err
			}
		}
	}
	return nil
}

func invoiceEwayToReferencesDown(ctx context.Context, tx pgx.Tx) error {
	tables := []string{"quotation_invoices", "draft_invoices", "posted_invoices", "cancelled_invoices"}
	for _, table := range tables {
		if _, err := tx.Exec(ctx, `ALTER TABLE `+table+` ADD COLUMN IF NOT EXISTS eway_bill_number text`); err != nil {
			return err
		}
	}
	return nil
}

func createFinanceInvoicesUp(ctx context.Context, tx pgx.Tx) error {
	statements := []string{
		`CREATE EXTENSION IF NOT EXISTS pg_trgm WITH SCHEMA public`,
		`CREATE SEQUENCE IF NOT EXISTS invoice_number_seq`,
		`CREATE SEQUENCE IF NOT EXISTS quotation_number_seq`,

		`CREATE TABLE quotation_payment_terms (id bigserial PRIMARY KEY, created_at timestamptz, updated_at timestamptz)`,
		`CREATE TABLE quotation_payment_term_lines (
			id bigserial PRIMARY KEY, created_at timestamptz, updated_at timestamptz,
			quotation_payment_term_id bigint NOT NULL REFERENCES quotation_payment_terms(id) ON UPDATE CASCADE ON DELETE CASCADE,
			line_order integer NOT NULL, date_kind varchar(32) NOT NULL, due_date date, due_duration bigint,
			amount_kind varchar(32) NOT NULL, amount numeric(19,6), amount_percentage numeric(19,6)
		)`,
		`CREATE TABLE quotation_invoices (
			id bigserial PRIMARY KEY, created_at timestamptz, updated_at timestamptz,
			number text COLLATE public.natural_sort, reference text, eway_bill_number text, payment_reference text, bank_account_id bigint REFERENCES bank_accounts.bank_accounts(id) ON UPDATE CASCADE ON DELETE SET NULL, remarks text,
			datetime timestamptz NOT NULL, delivery_date date,
			transacting_party_id bigint NOT NULL REFERENCES transacting_party.transacting_parties(id) ON UPDATE CASCADE ON DELETE RESTRICT,
			quotation_payment_term_id bigint UNIQUE REFERENCES quotation_payment_terms(id) ON UPDATE CASCADE ON DELETE SET NULL
		)`,
		`CREATE INDEX idx_quotation_invoices_transacting_party_id ON quotation_invoices (transacting_party_id)`,
		`CREATE TABLE quotation_invoice_lines (
			id bigserial PRIMARY KEY, created_at timestamptz, updated_at timestamptz,
			quotation_invoice_id bigint NOT NULL REFERENCES quotation_invoices(id) ON UPDATE CASCADE ON DELETE CASCADE,
			product_id bigint REFERENCES finance_products.products(id) ON UPDATE CASCADE ON DELETE SET NULL,
			product_name text NOT NULL, product_remarks text, hsn_code bigint,
			variable_types text NOT NULL DEFAULT '{}', sales_price_formula text NOT NULL DEFAULT '',
			rate numeric(19,6) NOT NULL, quantity numeric(19,6) NOT NULL,
			qty_kind text NOT NULL DEFAULT 'quantity', qty_unit text NOT NULL DEFAULT 'Number',
			variable_values text NOT NULL DEFAULT '{}', pre_tax_amount numeric(19,6) NOT NULL DEFAULT 0, remarks text
		)`,
		`CREATE TABLE quotation_invoice_taxes (
			quotation_invoice_id bigint NOT NULL REFERENCES quotation_invoices(id) ON UPDATE CASCADE ON DELETE CASCADE,
			tax_id bigint NOT NULL REFERENCES finance_taxes.taxes(id) ON UPDATE CASCADE ON DELETE RESTRICT,
			PRIMARY KEY (quotation_invoice_id, tax_id)
		)`,
		`CREATE TABLE quotation_invoice_line_taxes (
			quotation_invoice_line_id bigint NOT NULL REFERENCES quotation_invoice_lines(id) ON UPDATE CASCADE ON DELETE CASCADE,
			tax_id bigint NOT NULL REFERENCES finance_taxes.taxes(id) ON UPDATE CASCADE ON DELETE RESTRICT,
			PRIMARY KEY (quotation_invoice_line_id, tax_id)
		)`,

		`CREATE TABLE draft_payment_terms (id bigserial PRIMARY KEY, created_at timestamptz, updated_at timestamptz)`,
		`CREATE TABLE draft_payment_term_lines (
			id bigserial PRIMARY KEY, created_at timestamptz, updated_at timestamptz,
			draft_payment_term_id bigint NOT NULL REFERENCES draft_payment_terms(id) ON UPDATE CASCADE ON DELETE CASCADE,
			line_order integer NOT NULL, date_kind varchar(32) NOT NULL, due_date date, due_duration bigint,
			amount_kind varchar(32) NOT NULL, amount numeric(19,6), amount_percentage numeric(19,6)
		)`,
		`CREATE TABLE draft_invoices (
			id bigserial PRIMARY KEY, created_at timestamptz, updated_at timestamptz,
			number text COLLATE public.natural_sort, reference text, eway_bill_number text, payment_reference text, bank_account_id bigint REFERENCES bank_accounts.bank_accounts(id) ON UPDATE CASCADE ON DELETE SET NULL, remarks text,
			datetime timestamptz NOT NULL, delivery_date date,
			transacting_party_id bigint NOT NULL REFERENCES transacting_party.transacting_parties(id) ON UPDATE CASCADE ON DELETE RESTRICT,
			draft_payment_term_id bigint UNIQUE REFERENCES draft_payment_terms(id) ON UPDATE CASCADE ON DELETE SET NULL
		)`,
		`CREATE INDEX idx_draft_invoices_transacting_party_id ON draft_invoices (transacting_party_id)`,
		`CREATE INDEX draft_invoices_number_trgm_idx ON draft_invoices USING gin (lower(number) public.gin_trgm_ops)`,
		`CREATE TABLE draft_invoice_lines (
			id bigserial PRIMARY KEY, created_at timestamptz, updated_at timestamptz,
			draft_invoice_id bigint NOT NULL REFERENCES draft_invoices(id) ON UPDATE CASCADE ON DELETE CASCADE,
			product_id bigint REFERENCES finance_products.products(id) ON UPDATE CASCADE ON DELETE SET NULL,
			product_name text NOT NULL, product_remarks text, hsn_code bigint,
			variable_types text NOT NULL DEFAULT '{}', sales_price_formula text NOT NULL DEFAULT '',
			rate numeric(19,6) NOT NULL, quantity numeric(19,6) NOT NULL,
			qty_kind text NOT NULL DEFAULT 'quantity', qty_unit text NOT NULL DEFAULT 'Number',
			variable_values text NOT NULL DEFAULT '{}', pre_tax_amount numeric(19,6) NOT NULL DEFAULT 0, remarks text
		)`,
		`CREATE TABLE draft_invoice_taxes (
			draft_invoice_id bigint NOT NULL REFERENCES draft_invoices(id) ON UPDATE CASCADE ON DELETE CASCADE,
			tax_id bigint NOT NULL REFERENCES finance_taxes.taxes(id) ON UPDATE CASCADE ON DELETE RESTRICT,
			PRIMARY KEY (draft_invoice_id, tax_id)
		)`,
		`CREATE TABLE draft_invoice_line_taxes (
			draft_invoice_line_id bigint NOT NULL REFERENCES draft_invoice_lines(id) ON UPDATE CASCADE ON DELETE CASCADE,
			tax_id bigint NOT NULL REFERENCES finance_taxes.taxes(id) ON UPDATE CASCADE ON DELETE RESTRICT,
			PRIMARY KEY (draft_invoice_line_id, tax_id)
		)`,

		`CREATE TABLE posted_payment_terms (id bigserial PRIMARY KEY, created_at timestamptz, updated_at timestamptz)`,
		`CREATE TABLE posted_payment_term_lines (
			id bigserial PRIMARY KEY, created_at timestamptz, updated_at timestamptz,
			posted_payment_term_id bigint NOT NULL REFERENCES posted_payment_terms(id) ON UPDATE CASCADE ON DELETE CASCADE,
			line_order integer NOT NULL, due_date date NOT NULL, amount numeric(19,6) NOT NULL
		)`,
		`CREATE TABLE posted_invoices (
			id bigserial PRIMARY KEY, created_at timestamptz, updated_at timestamptz,
			posted_at timestamptz,
			number text COLLATE public.natural_sort NOT NULL UNIQUE, reference text, eway_bill_number text, payment_reference text, bank_account_id bigint REFERENCES bank_accounts.bank_accounts(id) ON UPDATE CASCADE ON DELETE SET NULL, remarks text,
			journal_id bigint NOT NULL REFERENCES finance_accounts.journals(id) ON UPDATE CASCADE ON DELETE RESTRICT,
			datetime timestamptz NOT NULL, delivery_date date,
			transacting_party_id bigint NOT NULL REFERENCES transacting_party.transacting_parties(id) ON UPDATE CASCADE ON DELETE RESTRICT,
			journal_entry_id bigint NOT NULL REFERENCES finance_accounts.journal_entries(id) ON UPDATE CASCADE ON DELETE RESTRICT,
			posted_payment_term_id bigint UNIQUE REFERENCES posted_payment_terms(id) ON UPDATE CASCADE ON DELETE SET NULL
		)`,
		`CREATE INDEX idx_posted_invoices_transacting_party_id ON posted_invoices (transacting_party_id)`,
		`CREATE INDEX posted_invoices_number_trgm_idx ON posted_invoices USING gin (lower(number) public.gin_trgm_ops)`,
		`CREATE TABLE posted_invoice_lines (
			id bigserial PRIMARY KEY, created_at timestamptz, updated_at timestamptz,
			posted_invoice_id bigint NOT NULL REFERENCES posted_invoices(id) ON UPDATE CASCADE ON DELETE CASCADE,
			product_id bigint REFERENCES finance_products.products(id) ON UPDATE CASCADE ON DELETE SET NULL,
			product_name text NOT NULL, product_remarks text, hsn_code bigint,
			variable_types text NOT NULL DEFAULT '{}', sales_price_formula text NOT NULL DEFAULT '',
			rate numeric(19,6) NOT NULL, quantity numeric(19,6) NOT NULL,
			qty_kind text NOT NULL DEFAULT 'quantity', qty_unit text NOT NULL DEFAULT 'Number',
			variable_values text NOT NULL DEFAULT '{}', pre_tax_amount numeric(19,6) NOT NULL DEFAULT 0, remarks text,
			journal_entry_item_id bigint NOT NULL REFERENCES finance_accounts.journal_entry_items(id) ON UPDATE CASCADE ON DELETE RESTRICT
		)`,
		`CREATE TABLE posted_invoice_taxes (
			posted_invoice_id bigint NOT NULL REFERENCES posted_invoices(id) ON UPDATE CASCADE ON DELETE CASCADE,
			tax_id bigint NOT NULL REFERENCES finance_taxes.taxes(id) ON UPDATE CASCADE ON DELETE RESTRICT,
			PRIMARY KEY (posted_invoice_id, tax_id)
		)`,
		`CREATE TABLE posted_invoice_line_taxes (
			posted_invoice_line_id bigint NOT NULL REFERENCES posted_invoice_lines(id) ON UPDATE CASCADE ON DELETE CASCADE,
			tax_id bigint NOT NULL REFERENCES finance_taxes.taxes(id) ON UPDATE CASCADE ON DELETE RESTRICT,
			PRIMARY KEY (posted_invoice_line_id, tax_id)
		)`,

		`CREATE TABLE cancelled_invoices (
			id bigserial PRIMARY KEY, created_at timestamptz, updated_at timestamptz,
			posted_invoice_id bigint NOT NULL UNIQUE REFERENCES posted_invoices(id) ON UPDATE CASCADE ON DELETE RESTRICT,
			posted_at timestamptz, cancelled_at timestamptz,
			number text COLLATE public.natural_sort NOT NULL UNIQUE, reference text, eway_bill_number text, payment_reference text, bank_account_id bigint REFERENCES bank_accounts.bank_accounts(id) ON UPDATE CASCADE ON DELETE SET NULL, remarks text,
			credit_note_id bigint NOT NULL REFERENCES finance_creditnotes.credit_notes(id) ON UPDATE CASCADE ON DELETE RESTRICT,
			journal_id bigint NOT NULL REFERENCES finance_accounts.journals(id) ON UPDATE CASCADE ON DELETE RESTRICT,
			datetime timestamptz NOT NULL, delivery_date date,
			transacting_party_id bigint NOT NULL REFERENCES transacting_party.transacting_parties(id) ON UPDATE CASCADE ON DELETE RESTRICT,
			posted_payment_term_id bigint UNIQUE REFERENCES posted_payment_terms(id) ON UPDATE CASCADE ON DELETE SET NULL
		)`,
		`CREATE TABLE cancelled_invoice_lines (
			id bigserial PRIMARY KEY, created_at timestamptz, updated_at timestamptz,
			cancelled_invoice_id bigint NOT NULL REFERENCES cancelled_invoices(id) ON UPDATE CASCADE ON DELETE CASCADE,
			product_id bigint REFERENCES finance_products.products(id) ON UPDATE CASCADE ON DELETE SET NULL,
			product_name text NOT NULL, product_remarks text, hsn_code bigint,
			variable_types text NOT NULL DEFAULT '{}', sales_price_formula text NOT NULL DEFAULT '',
			rate numeric(19,6) NOT NULL, quantity numeric(19,6) NOT NULL,
			qty_kind text NOT NULL DEFAULT 'quantity', qty_unit text NOT NULL DEFAULT 'Number',
			variable_values text NOT NULL DEFAULT '{}', pre_tax_amount numeric(19,6) NOT NULL DEFAULT 0, remarks text,
			journal_entry_item_id bigint NOT NULL REFERENCES finance_accounts.journal_entry_items(id) ON UPDATE CASCADE ON DELETE RESTRICT
		)`,
		`CREATE TABLE cancelled_invoice_taxes (
			cancelled_invoice_id bigint NOT NULL REFERENCES cancelled_invoices(id) ON UPDATE CASCADE ON DELETE CASCADE,
			tax_id bigint NOT NULL REFERENCES finance_taxes.taxes(id) ON UPDATE CASCADE ON DELETE RESTRICT,
			PRIMARY KEY (cancelled_invoice_id, tax_id)
		)`,
		`CREATE TABLE cancelled_invoice_line_taxes (
			cancelled_invoice_line_id bigint NOT NULL REFERENCES cancelled_invoice_lines(id) ON UPDATE CASCADE ON DELETE CASCADE,
			tax_id bigint NOT NULL REFERENCES finance_taxes.taxes(id) ON UPDATE CASCADE ON DELETE RESTRICT,
			PRIMARY KEY (cancelled_invoice_line_id, tax_id)
		)`,

		`CREATE TABLE partially_paid_invoices (
			id bigserial PRIMARY KEY, created_at timestamptz, updated_at timestamptz,
			payment_id bigint NOT NULL UNIQUE REFERENCES finance_payments.payments(id) ON UPDATE CASCADE ON DELETE RESTRICT,
			posted_invoice_id bigint NOT NULL REFERENCES posted_invoices(id) ON UPDATE CASCADE ON DELETE RESTRICT,
			prior_partially_paid_invoice_id bigint REFERENCES partially_paid_invoices(id) ON UPDATE CASCADE ON DELETE RESTRICT
		)`,
		`CREATE TABLE paid_invoices (
			id bigserial PRIMARY KEY, created_at timestamptz, updated_at timestamptz,
			payment_id bigint NOT NULL UNIQUE REFERENCES finance_payments.payments(id) ON UPDATE CASCADE ON DELETE RESTRICT,
			posted_invoice_id bigint NOT NULL UNIQUE REFERENCES posted_invoices(id) ON UPDATE CASCADE ON DELETE RESTRICT,
			prior_partially_paid_invoice_id bigint REFERENCES partially_paid_invoices(id) ON UPDATE CASCADE ON DELETE RESTRICT
		)`,
		`CREATE TABLE invoice_preferences (
			id bigserial PRIMARY KEY, created_at timestamptz, updated_at timestamptz,
			invoice_number_format text, quotation_number_format text, invoice_pdf_template text,
			company_name text, company_address text, company_phone text, default_bank_account_id bigint REFERENCES bank_accounts.bank_accounts(id) ON UPDATE CASCADE ON DELETE SET NULL
		)`,
		`INSERT INTO invoice_preferences (id, created_at, updated_at, invoice_number_format, quotation_number_format)
		 VALUES (1, now(), now(), 'INV/{{FISCAL_CODE}}/{{POSTED_SEQ}}', 'QT/{{FISCAL_CODE}}/{{POSTED_SEQ}}')
		 ON CONFLICT (id) DO NOTHING`,
		`SELECT setval(pg_get_serial_sequence('invoice_preferences', 'id'), GREATEST((SELECT COALESCE(MAX(id), 1) FROM invoice_preferences), 1))`,
	}
	for _, stmt := range statements {
		if _, err := tx.Exec(ctx, stmt); err != nil {
			return err
		}
	}
	return nil
}

func createFinanceInvoicesDown(ctx context.Context, tx pgx.Tx) error {
	statements := []string{
		`DROP TABLE IF EXISTS invoice_preferences CASCADE`,
		`DROP TABLE IF EXISTS paid_invoices CASCADE`,
		`DROP TABLE IF EXISTS partially_paid_invoices CASCADE`,
		`DROP TABLE IF EXISTS cancelled_invoice_line_taxes CASCADE`,
		`DROP TABLE IF EXISTS cancelled_invoice_taxes CASCADE`,
		`DROP TABLE IF EXISTS cancelled_invoice_lines CASCADE`,
		`DROP TABLE IF EXISTS cancelled_invoices CASCADE`,
		`DROP TABLE IF EXISTS posted_invoice_line_taxes CASCADE`,
		`DROP TABLE IF EXISTS posted_invoice_taxes CASCADE`,
		`DROP TABLE IF EXISTS posted_invoice_lines CASCADE`,
		`DROP TABLE IF EXISTS posted_invoices CASCADE`,
		`DROP TABLE IF EXISTS posted_payment_term_lines CASCADE`,
		`DROP TABLE IF EXISTS posted_payment_terms CASCADE`,
		`DROP TABLE IF EXISTS draft_invoice_line_taxes CASCADE`,
		`DROP TABLE IF EXISTS draft_invoice_taxes CASCADE`,
		`DROP TABLE IF EXISTS draft_invoice_lines CASCADE`,
		`DROP TABLE IF EXISTS draft_invoices CASCADE`,
		`DROP TABLE IF EXISTS draft_payment_term_lines CASCADE`,
		`DROP TABLE IF EXISTS draft_payment_terms CASCADE`,
		`DROP TABLE IF EXISTS quotation_invoice_line_taxes CASCADE`,
		`DROP TABLE IF EXISTS quotation_invoice_taxes CASCADE`,
		`DROP TABLE IF EXISTS quotation_invoice_lines CASCADE`,
		`DROP TABLE IF EXISTS quotation_invoices CASCADE`,
		`DROP TABLE IF EXISTS quotation_payment_term_lines CASCADE`,
		`DROP TABLE IF EXISTS quotation_payment_terms CASCADE`,
		`DROP SEQUENCE IF EXISTS quotation_number_seq`,
		`DROP SEQUENCE IF EXISTS invoice_number_seq`,
	}
	for _, stmt := range statements {
		if _, err := tx.Exec(ctx, stmt); err != nil {
			return err
		}
	}
	return nil
}
