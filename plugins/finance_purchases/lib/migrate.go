package lib

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/lariv-in/lariv/core"
	financecommon "github.com/lariv-in/lariv/plugins/finance_common/lib"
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
	registry.Add(busNamespace, migration.Migration{
		Name:    "optional_draft_purchase_line_product",
		Version: 2,
		Up:      optionalDraftPurchaseLineProductUp,
		Down:    optionalDraftPurchaseLineProductDown,
	})
	registry.Add(busNamespace, migration.Migration{
		Name:    "purchase_line_hsn_code",
		Version: 3,
		Up:      purchaseLineHSNCodeUp,
		Down:    purchaseLineHSNCodeDown,
	})
	registry.Add(busNamespace, migration.Migration{
		Name:    "purchase_vnode",
		Version: 4,
		Up:      purchaseVNodeUp,
		Down:    purchaseVNodeDown,
	})
	registry.Add(busNamespace, migration.Migration{
		Name:    "purchase_references_jsonb",
		Version: 5,
		Up:      purchaseReferencesJSONBUp,
		Down:    purchaseReferencesJSONBDown,
	})
	registry.Add(busNamespace, migration.Migration{
		Name:    "purchase_internal_number",
		Version: 6,
		Up:      purchaseInternalNumberUp,
		Down:    purchaseInternalNumberDown,
	})
	registry.Add(busNamespace, migration.Migration{
		Name:    "purchase_preferences_default_references",
		Version: 7,
		Up:      purchasePreferencesDefaultReferencesUp,
		Down:    purchasePreferencesDefaultReferencesDown,
	})
	registry.Add(busNamespace, migration.Migration{
		Name:    "purchase_preferences_signature",
		Version: 8,
		Up:      purchasePreferencesSignatureUp,
		Down:    purchasePreferencesSignatureDown,
	})
	return nil
}

func purchasePreferencesDefaultReferencesUp(ctx context.Context, tx pgx.Tx) error {
	_, err := tx.Exec(ctx, `ALTER TABLE purchase_preferences ADD COLUMN IF NOT EXISTS default_references jsonb NOT NULL DEFAULT '[]'::jsonb`)
	return err
}

func purchasePreferencesDefaultReferencesDown(ctx context.Context, tx pgx.Tx) error {
	_, err := tx.Exec(ctx, `ALTER TABLE purchase_preferences DROP COLUMN IF EXISTS default_references`)
	return err
}

func purchasePreferencesSignatureUp(ctx context.Context, tx pgx.Tx) error {
	statements := []string{
		`ALTER TABLE purchase_preferences ADD COLUMN IF NOT EXISTS signature_vnode_id bigint REFERENCES filesystem.filesystem_nodes(id) ON UPDATE CASCADE ON DELETE SET NULL`,
		`CREATE INDEX IF NOT EXISTS idx_purchase_preferences_signature_vnode_id ON purchase_preferences (signature_vnode_id)`,
	}
	for _, stmt := range statements {
		if _, err := tx.Exec(ctx, stmt); err != nil {
			return err
		}
	}
	return nil
}

func purchasePreferencesSignatureDown(ctx context.Context, tx pgx.Tx) error {
	statements := []string{
		`DROP INDEX IF EXISTS idx_purchase_preferences_signature_vnode_id`,
		`ALTER TABLE purchase_preferences DROP COLUMN IF EXISTS signature_vnode_id`,
	}
	for _, stmt := range statements {
		if _, err := tx.Exec(ctx, stmt); err != nil {
			return err
		}
	}
	return nil
}

func purchaseInternalNumberUp(ctx context.Context, tx pgx.Tx) error {
	for _, table := range []string{"draft_purchases", "posted_purchases", "cancelled_purchases"} {
		if _, err := tx.Exec(ctx, `ALTER TABLE `+table+` ADD COLUMN IF NOT EXISTS internal_number text COLLATE public.natural_sort`); err != nil {
			return err
		}
	}

	var fmtStr string
	err := tx.QueryRow(ctx, `SELECT COALESCE(NULLIF(purchase_number_format, ''), $1) FROM purchase_preferences WHERE id = 1`, defaultPurchaseNumFmt).Scan(&fmtStr)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	if fmtStr == "" {
		fmtStr = defaultPurchaseNumFmt
	}

	type rowRef struct {
		id int64
		dt time.Time
	}
	var drafts []rowRef
	rows, err := tx.Query(ctx, `SELECT id, datetime FROM draft_purchases WHERE internal_number IS NULL ORDER BY id`)
	if err != nil {
		return err
	}
	for rows.Next() {
		var r rowRef
		if err := rows.Scan(&r.id, &r.dt); err != nil {
			rows.Close()
			return err
		}
		drafts = append(drafts, r)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, d := range drafts {
		var seq int64
		if err := tx.QueryRow(ctx, `SELECT nextval('purchase_number_seq')`).Scan(&seq); err != nil {
			return err
		}
		num, err := financecommon.RenderNumberTemplate(fmtStr, financecommon.NewNumberTemplateData(seq, d.dt, "PUR"))
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE draft_purchases SET internal_number = $1 WHERE id = $2`, num, d.id); err != nil {
			return err
		}
	}

	if _, err := tx.Exec(ctx, `
		UPDATE posted_purchases p
		SET internal_number = d.internal_number
		FROM draft_purchases d
		WHERE d.id = p.draft_purchase_id AND p.internal_number IS NULL`); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `
		UPDATE cancelled_purchases c
		SET internal_number = p.internal_number
		FROM posted_purchases p
		WHERE p.id = c.posted_purchase_id AND c.internal_number IS NULL`); err != nil {
		return err
	}

	statements := []string{
		`ALTER TABLE draft_purchases ALTER COLUMN internal_number SET NOT NULL`,
		`ALTER TABLE draft_purchases ADD CONSTRAINT draft_purchases_internal_number_key UNIQUE (internal_number)`,
		`CREATE INDEX IF NOT EXISTS draft_purchases_internal_number_trgm_idx ON draft_purchases USING gin (lower(internal_number) public.gin_trgm_ops)`,
		`ALTER TABLE posted_purchases ALTER COLUMN internal_number SET NOT NULL`,
		`ALTER TABLE posted_purchases ADD CONSTRAINT posted_purchases_internal_number_key UNIQUE (internal_number)`,
		`CREATE INDEX IF NOT EXISTS posted_purchases_internal_number_trgm_idx ON posted_purchases USING gin (lower(internal_number) public.gin_trgm_ops)`,
		`ALTER TABLE cancelled_purchases ALTER COLUMN internal_number SET NOT NULL`,
		`ALTER TABLE cancelled_purchases ADD CONSTRAINT cancelled_purchases_internal_number_key UNIQUE (internal_number)`,
		`CREATE INDEX IF NOT EXISTS cancelled_purchases_internal_number_trgm_idx ON cancelled_purchases USING gin (lower(internal_number) public.gin_trgm_ops)`,
		`ALTER TABLE posted_purchases DROP CONSTRAINT IF EXISTS posted_purchases_number_key`,
		`ALTER TABLE cancelled_purchases DROP CONSTRAINT IF EXISTS cancelled_purchases_number_key`,
	}
	for _, stmt := range statements {
		if _, err := tx.Exec(ctx, stmt); err != nil {
			return err
		}
	}
	return nil
}

func purchaseInternalNumberDown(ctx context.Context, tx pgx.Tx) error {
	statements := []string{
		`DROP INDEX IF EXISTS draft_purchases_internal_number_trgm_idx`,
		`DROP INDEX IF EXISTS posted_purchases_internal_number_trgm_idx`,
		`DROP INDEX IF EXISTS cancelled_purchases_internal_number_trgm_idx`,
		`ALTER TABLE draft_purchases DROP CONSTRAINT IF EXISTS draft_purchases_internal_number_key`,
		`ALTER TABLE posted_purchases DROP CONSTRAINT IF EXISTS posted_purchases_internal_number_key`,
		`ALTER TABLE cancelled_purchases DROP CONSTRAINT IF EXISTS cancelled_purchases_internal_number_key`,
		`ALTER TABLE draft_purchases DROP COLUMN IF EXISTS internal_number`,
		`ALTER TABLE posted_purchases DROP COLUMN IF EXISTS internal_number`,
		`ALTER TABLE cancelled_purchases DROP COLUMN IF EXISTS internal_number`,
		`ALTER TABLE posted_purchases ADD CONSTRAINT posted_purchases_number_key UNIQUE (number)`,
		`ALTER TABLE cancelled_purchases ADD CONSTRAINT cancelled_purchases_number_key UNIQUE (number)`,
	}
	for _, stmt := range statements {
		if _, err := tx.Exec(ctx, stmt); err != nil {
			return err
		}
	}
	return nil
}

// optionalDraftPurchaseLineProductUp lets a draft purchase line have no product. The line
// stores its own name, so the name is backfilled from the product for existing lines.
// search_path during Up is only finance_purchases, so the products table is schema-qualified.
func optionalDraftPurchaseLineProductUp(ctx context.Context, tx pgx.Tx) error {
	statements := []string{
		`ALTER TABLE draft_purchase_lines ALTER COLUMN product_id DROP NOT NULL`,
		`ALTER TABLE draft_purchase_lines ADD COLUMN IF NOT EXISTS product_name text NOT NULL DEFAULT ''`,
		`UPDATE draft_purchase_lines l SET product_name = p.name FROM finance_products.products p WHERE p.id = l.product_id AND l.product_name = ''`,
	}
	for _, stmt := range statements {
		if _, err := tx.Exec(ctx, stmt); err != nil {
			return err
		}
	}
	return nil
}

// optionalDraftPurchaseLineProductDown restores the NOT NULL product link. Draft lines
// without a product cannot satisfy it, so they are deleted first.
func optionalDraftPurchaseLineProductDown(ctx context.Context, tx pgx.Tx) error {
	statements := []string{
		`DELETE FROM draft_purchase_lines WHERE product_id IS NULL`,
		`ALTER TABLE draft_purchase_lines ALTER COLUMN product_id SET NOT NULL`,
		`ALTER TABLE draft_purchase_lines DROP COLUMN IF EXISTS product_name`,
	}
	for _, stmt := range statements {
		if _, err := tx.Exec(ctx, stmt); err != nil {
			return err
		}
	}
	return nil
}

func purchaseReferencesJSONBUp(ctx context.Context, tx pgx.Tx) error {
	if _, err := tx.Exec(ctx, `DROP INDEX IF EXISTS draft_purchases_reference_trgm_idx`); err != nil {
		return err
	}
	tables := []string{"draft_purchases", "posted_purchases", "cancelled_purchases"}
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

func purchaseReferencesJSONBDown(ctx context.Context, tx pgx.Tx) error {
	tables := []string{"draft_purchases", "posted_purchases", "cancelled_purchases"}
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
	_, err := tx.Exec(ctx, `CREATE INDEX IF NOT EXISTS draft_purchases_reference_trgm_idx ON draft_purchases USING gin (lower(reference) public.gin_trgm_ops)`)
	return err
}

// purchaseLineHSNCodeUp adds hsn_code to all purchase line tables and backfills it from products
// for existing rows so purchase lines become the source of truth for HSN/SAC.
func purchaseLineHSNCodeUp(ctx context.Context, tx pgx.Tx) error {
	statements := []string{
		`ALTER TABLE draft_purchase_lines ADD COLUMN IF NOT EXISTS hsn_code bigint`,
		`ALTER TABLE posted_purchase_lines ADD COLUMN IF NOT EXISTS hsn_code bigint`,
		`ALTER TABLE cancelled_purchase_lines ADD COLUMN IF NOT EXISTS hsn_code bigint`,
		`UPDATE draft_purchase_lines l SET hsn_code = p.hsn_code FROM finance_products.products p WHERE p.id = l.product_id AND l.hsn_code IS NULL`,
		`UPDATE posted_purchase_lines l SET hsn_code = p.hsn_code FROM finance_products.products p WHERE p.id = l.product_id AND l.hsn_code IS NULL`,
		`UPDATE cancelled_purchase_lines l SET hsn_code = p.hsn_code FROM finance_products.products p WHERE p.id = l.product_id AND l.hsn_code IS NULL`,
	}
	for _, stmt := range statements {
		if _, err := tx.Exec(ctx, stmt); err != nil {
			return err
		}
	}
	return nil
}

func purchaseLineHSNCodeDown(ctx context.Context, tx pgx.Tx) error {
	statements := []string{
		`ALTER TABLE draft_purchase_lines DROP COLUMN IF EXISTS hsn_code`,
		`ALTER TABLE posted_purchase_lines DROP COLUMN IF EXISTS hsn_code`,
		`ALTER TABLE cancelled_purchase_lines DROP COLUMN IF EXISTS hsn_code`,
	}
	for _, stmt := range statements {
		if _, err := tx.Exec(ctx, stmt); err != nil {
			return err
		}
	}
	return nil
}

func purchaseVNodeUp(ctx context.Context, tx pgx.Tx) error {
	statements := []string{
		`ALTER TABLE draft_purchases ADD COLUMN IF NOT EXISTS vnode_id bigint REFERENCES filesystem.filesystem_nodes(id) ON UPDATE CASCADE ON DELETE SET NULL`,
		`ALTER TABLE posted_purchases ADD COLUMN IF NOT EXISTS vnode_id bigint REFERENCES filesystem.filesystem_nodes(id) ON UPDATE CASCADE ON DELETE SET NULL`,
		`ALTER TABLE cancelled_purchases ADD COLUMN IF NOT EXISTS vnode_id bigint REFERENCES filesystem.filesystem_nodes(id) ON UPDATE CASCADE ON DELETE SET NULL`,
	}
	for _, stmt := range statements {
		if _, err := tx.Exec(ctx, stmt); err != nil {
			return err
		}
	}
	return nil
}

func purchaseVNodeDown(ctx context.Context, tx pgx.Tx) error {
	statements := []string{
		`ALTER TABLE draft_purchases DROP COLUMN IF EXISTS vnode_id`,
		`ALTER TABLE posted_purchases DROP COLUMN IF EXISTS vnode_id`,
		`ALTER TABLE cancelled_purchases DROP COLUMN IF EXISTS vnode_id`,
	}
	for _, stmt := range statements {
		if _, err := tx.Exec(ctx, stmt); err != nil {
			return err
		}
	}
	return nil
}

func createFinancePurchasesUp(ctx context.Context, tx pgx.Tx) error {
	statements := []string{
		`CREATE EXTENSION IF NOT EXISTS pg_trgm WITH SCHEMA public`,
		`CREATE SEQUENCE IF NOT EXISTS purchase_number_seq`,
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
			transacting_party_id bigint NOT NULL REFERENCES transacting_party.transacting_parties(id) ON UPDATE CASCADE ON DELETE RESTRICT,
			draft_payment_term_id bigint UNIQUE REFERENCES draft_purchase_payment_terms(id) ON UPDATE CASCADE ON DELETE SET NULL
		)`,
		`CREATE INDEX idx_draft_purchases_transacting_party_id ON draft_purchases (transacting_party_id)`,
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
			transacting_party_id bigint NOT NULL REFERENCES transacting_party.transacting_parties(id) ON UPDATE CASCADE ON DELETE RESTRICT,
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
			transacting_party_id bigint NOT NULL REFERENCES transacting_party.transacting_parties(id) ON UPDATE CASCADE ON DELETE RESTRICT,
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
		`DROP SEQUENCE IF EXISTS purchase_number_seq`,
	}
	for _, stmt := range statements {
		if _, err := tx.Exec(ctx, stmt); err != nil {
			return err
		}
	}
	return nil
}
