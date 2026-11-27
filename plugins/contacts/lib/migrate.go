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
	registry.Add("contacts", migration.Migration{
		Name:    "create_contacts",
		Version: 1,
		Up:      createContactsUp,
		Down:    createContactsDown,
	})
	return nil
}

func createContactsUp(ctx context.Context, tx pgx.Tx) error {
	// pgx Exec uses the extended protocol and rejects multiple statements in one call.
	// search_path during Up is only the contacts schema, so public.* and companies.* are qualified.
	statements := []string{
		`CREATE EXTENSION IF NOT EXISTS pg_trgm WITH SCHEMA public`,
		`CREATE TABLE contacts (
			id bigserial PRIMARY KEY,
			created_at timestamptz,
			updated_at timestamptz,
			company_id bigint REFERENCES companies.companies(id) ON DELETE SET NULL ON UPDATE CASCADE,
			name text NOT NULL,
			email text,
			phone text,
			is_primary boolean NOT NULL DEFAULT false
		)`,
		`CREATE INDEX idx_contacts_company_id ON contacts (company_id)`,
		`CREATE INDEX contacts_name_trgm ON contacts USING gin (name public.gin_trgm_ops)`,
		`CREATE INDEX contacts_email_trgm ON contacts USING gin (email public.gin_trgm_ops)`,
		`CREATE INDEX contacts_phone_trgm ON contacts USING gin (phone public.gin_trgm_ops)`,
	}
	for _, stmt := range statements {
		if _, err := tx.Exec(ctx, stmt); err != nil {
			return err
		}
	}
	return nil
}

func createContactsDown(ctx context.Context, tx pgx.Tx) error {
	statements := []string{
		`DROP TABLE IF EXISTS contacts`,
	}
	for _, stmt := range statements {
		if _, err := tx.Exec(ctx, stmt); err != nil {
			return err
		}
	}
	return nil
}
