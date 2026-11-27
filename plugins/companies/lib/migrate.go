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
	return nil
}

func createCompaniesUp(ctx context.Context, tx pgx.Tx) error {
	// pgx Exec uses the extended protocol and rejects multiple statements in one call.
	// search_path during Up is only the companies schema, so public.* and users.* are qualified.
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
