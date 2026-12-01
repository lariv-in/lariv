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
	registry.Add("companies", migration.Migration{
		Name:    "create_companies",
		Version: 1,
		Up:      createCompaniesUp,
		Down:    createCompaniesDown,
	})
	registry.Add("companies", migration.Migration{
		Name:    "company_logo_and_bank_account",
		Version: 2,
		Up:      companyLogoAndBankAccountUp,
		Down:    companyLogoAndBankAccountDown,
	})
	registry.Add("companies", migration.Migration{
		Name:    "drop_company_memberships_and_prefs",
		Version: 3,
		Up:      dropCompanyMembershipsAndPrefsUp,
		Down:    dropCompanyMembershipsAndPrefsDown,
	})
	return nil
}

func companyLogoAndBankAccountUp(ctx context.Context, tx pgx.Tx) error {
	statements := []string{
		`ALTER TABLE companies ADD COLUMN IF NOT EXISTS logo_vnode_id bigint REFERENCES filesystem.filesystem_nodes(id) ON UPDATE CASCADE ON DELETE SET NULL`,
		`ALTER TABLE companies ADD COLUMN IF NOT EXISTS bank_account_id bigint REFERENCES bank_accounts.bank_accounts(id) ON UPDATE CASCADE ON DELETE SET NULL`,
		`CREATE INDEX IF NOT EXISTS idx_companies_logo_vnode_id ON companies (logo_vnode_id)`,
		`CREATE INDEX IF NOT EXISTS idx_companies_bank_account_id ON companies (bank_account_id)`,
	}
	for _, stmt := range statements {
		if _, err := tx.Exec(ctx, stmt); err != nil {
			return err
		}
	}
	return nil
}

func companyLogoAndBankAccountDown(ctx context.Context, tx pgx.Tx) error {
	statements := []string{
		`DROP INDEX IF EXISTS idx_companies_bank_account_id`,
		`DROP INDEX IF EXISTS idx_companies_logo_vnode_id`,
		`ALTER TABLE companies DROP COLUMN IF EXISTS bank_account_id`,
		`ALTER TABLE companies DROP COLUMN IF EXISTS logo_vnode_id`,
	}
	for _, stmt := range statements {
		if _, err := tx.Exec(ctx, stmt); err != nil {
			return err
		}
	}
	return nil
}

func createCompaniesUp(ctx context.Context, tx pgx.Tx) error {
	// pgx Exec uses the extended protocol and rejects multiple statements in one call.
	// search_path during Up is only the companies schema, so public.* is qualified.
	statements := []string{
		`CREATE EXTENSION IF NOT EXISTS pg_trgm WITH SCHEMA public`,
		`CREATE TABLE companies (
			id bigserial PRIMARY KEY,
			created_at timestamptz,
			updated_at timestamptz,
			name text NOT NULL,
			address_line_1 text,
			address_line_2 text,
			city text,
			pincode text,
			state text,
			website text,
			gstin text,
			cin text,
			pan text,
			phone text,
			email text
		)`,
		`CREATE INDEX companies_name_trgm ON companies USING gin (name public.gin_trgm_ops)`,
		`CREATE INDEX companies_email_trgm ON companies USING gin (email public.gin_trgm_ops)`,
		`CREATE INDEX companies_city_trgm ON companies USING gin (city public.gin_trgm_ops)`,
	}
	for _, stmt := range statements {
		if _, err := tx.Exec(ctx, stmt); err != nil {
			return err
		}
	}
	return nil
}

func createCompaniesDown(ctx context.Context, tx pgx.Tx) error {
	statements := []string{
		`DROP TABLE IF EXISTS company_user_prefs`,
		`DROP TABLE IF EXISTS company_memberships`,
		`DROP TABLE IF EXISTS companies`,
	}
	for _, stmt := range statements {
		if _, err := tx.Exec(ctx, stmt); err != nil {
			return err
		}
	}
	return nil
}

func dropCompanyMembershipsAndPrefsUp(ctx context.Context, tx pgx.Tx) error {
	statements := []string{
		`DROP TABLE IF EXISTS company_user_prefs`,
		`DROP TABLE IF EXISTS company_memberships`,
	}
	for _, stmt := range statements {
		if _, err := tx.Exec(ctx, stmt); err != nil {
			return err
		}
	}
	return nil
}

func dropCompanyMembershipsAndPrefsDown(ctx context.Context, tx pgx.Tx) error {
	statements := []string{
		`CREATE TABLE company_memberships (
			id bigserial PRIMARY KEY,
			created_at timestamptz,
			updated_at timestamptz,
			user_id bigint NOT NULL REFERENCES users.users(id) ON DELETE CASCADE ON UPDATE CASCADE,
			company_id bigint NOT NULL REFERENCES companies(id) ON DELETE CASCADE ON UPDATE CASCADE,
			owned_by boolean NOT NULL DEFAULT false
		)`,
		`CREATE UNIQUE INDEX idx_company_memberships_user_company ON company_memberships (user_id, company_id)`,
		`CREATE INDEX idx_company_memberships_company_id ON company_memberships (company_id)`,
		`CREATE TABLE company_user_prefs (
			user_id bigint PRIMARY KEY REFERENCES users.users(id) ON DELETE CASCADE ON UPDATE CASCADE,
			active_company_id bigint REFERENCES companies(id) ON DELETE CASCADE ON UPDATE CASCADE,
			updated_at timestamptz
		)`,
	}
	for _, stmt := range statements {
		if _, err := tx.Exec(ctx, stmt); err != nil {
			return err
		}
	}
	return nil
}
