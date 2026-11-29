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
	registry.Add("bank_accounts", migration.Migration{
		Name:    "create_bank_accounts",
		Version: 1,
		Up:      createBankAccountsUp,
		Down:    createBankAccountsDown,
	})
	return nil
}

func createBankAccountsUp(ctx context.Context, tx pgx.Tx) error {
	// pgx Exec uses the extended protocol and rejects multiple statements in one call.
	// search_path during Up is only the bank_accounts schema, so public.* is qualified.
	statements := []string{
		`CREATE EXTENSION IF NOT EXISTS pg_trgm WITH SCHEMA public`,
		`CREATE TABLE IF NOT EXISTS bank_accounts (
			id bigserial PRIMARY KEY,
			created_at timestamptz,
			updated_at timestamptz,
			name text COLLATE "C" NOT NULL,
			account_number text COLLATE "C" NOT NULL,
			bank text COLLATE "C"
		)`,
		`CREATE INDEX IF NOT EXISTS idx_bank_accounts_name_trgm ON bank_accounts USING gin (name public.gin_trgm_ops)`,
		`CREATE INDEX IF NOT EXISTS idx_bank_accounts_account_number_trgm ON bank_accounts USING gin (account_number public.gin_trgm_ops)`,
		`CREATE INDEX IF NOT EXISTS idx_bank_accounts_bank_trgm ON bank_accounts USING gin (bank public.gin_trgm_ops)`,
	}
	for _, stmt := range statements {
		if _, err := tx.Exec(ctx, stmt); err != nil {
			return err
		}
	}
	return nil
}

func createBankAccountsDown(ctx context.Context, tx pgx.Tx) error {
	statements := []string{
		`DROP TABLE IF EXISTS bank_accounts`,
	}
	for _, stmt := range statements {
		if _, err := tx.Exec(ctx, stmt); err != nil {
			return err
		}
	}
	return nil
}
