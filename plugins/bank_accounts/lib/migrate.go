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
	registry.Add("bank_accounts", migration.Migration{
		Name:    "create_banks_directory",
		Version: 2,
		Up:      createBanksDirectoryUp,
		Down:    createBanksDirectoryDown,
	})
	registry.Add("bank_accounts", migration.Migration{
		Name:    "bank_accounts_ifsc_fk",
		Version: 3,
		Up:      bankAccountsIfscFKUp,
		Down:    bankAccountsIfscFKDown,
	})
	return nil
}

// createBanksDirectoryUp creates the per-branch IFSC directory and its sync marker.
func createBanksDirectoryUp(ctx context.Context, tx pgx.Tx) error {
	statements := []string{
		`CREATE TABLE IF NOT EXISTS banks (
			id bigserial PRIMARY KEY,
			created_at timestamptz,
			updated_at timestamptz,
			bank_name text COLLATE "C",
			bank_code text COLLATE "C" NOT NULL,
			ifsc text COLLATE "C" NOT NULL,
			branch_name text COLLATE "C",
			center text COLLATE "C",
			district text COLLATE "C",
			state text COLLATE "C",
			address text COLLATE "C",
			contact text COLLATE "C",
			imps boolean NOT NULL DEFAULT false,
			rtgs boolean NOT NULL DEFAULT false,
			city text COLLATE "C",
			iso3166 text COLLATE "C",
			neft boolean NOT NULL DEFAULT false,
			micr text COLLATE "C",
			upi boolean NOT NULL DEFAULT false,
			swift text COLLATE "C",
			ach_credit boolean NOT NULL DEFAULT false,
			ach_debit boolean NOT NULL DEFAULT false,
			apbs boolean NOT NULL DEFAULT false,
			nach_debit boolean NOT NULL DEFAULT false,
			bank_type text COLLATE "C",
			CONSTRAINT banks_ifsc_key UNIQUE (ifsc)
		)`,
		`CREATE INDEX IF NOT EXISTS idx_banks_bank_code ON banks (bank_code)`,
		`CREATE INDEX IF NOT EXISTS idx_banks_bank_name_trgm ON banks USING gin (bank_name public.gin_trgm_ops)`,
		`CREATE INDEX IF NOT EXISTS idx_banks_branch_name_trgm ON banks USING gin (branch_name public.gin_trgm_ops)`,
		`CREATE INDEX IF NOT EXISTS idx_banks_city_trgm ON banks USING gin (city public.gin_trgm_ops)`,
		`CREATE TABLE IF NOT EXISTS bank_directory_syncs (
			id bigint PRIMARY KEY,
			last_success_at timestamptz NOT NULL
		)`,
	}
	return execAll(ctx, tx, statements)
}

func createBanksDirectoryDown(ctx context.Context, tx pgx.Tx) error {
	return execAll(ctx, tx, []string{
		`DROP TABLE IF EXISTS bank_directory_syncs`,
		`DROP TABLE IF EXISTS banks`,
	})
}

// bankAccountsIfscFKUp replaces the free-text bank column with an IFSC foreign key.
// Pre-existing rows have no IFSC, so the column stays nullable in the database
// and the application requires it on create and update.
func bankAccountsIfscFKUp(ctx context.Context, tx pgx.Tx) error {
	return execAll(ctx, tx, []string{
		`ALTER TABLE bank_accounts ADD COLUMN IF NOT EXISTS ifsc_code text COLLATE "C"`,
		`ALTER TABLE bank_accounts ADD CONSTRAINT fk_bank_accounts_ifsc_code
			FOREIGN KEY (ifsc_code) REFERENCES banks (ifsc) ON UPDATE CASCADE ON DELETE RESTRICT`,
		`CREATE INDEX IF NOT EXISTS idx_bank_accounts_ifsc_code ON bank_accounts (ifsc_code)`,
		`DROP INDEX IF EXISTS idx_bank_accounts_bank_trgm`,
		`ALTER TABLE bank_accounts DROP COLUMN IF EXISTS bank`,
	})
}

func bankAccountsIfscFKDown(ctx context.Context, tx pgx.Tx) error {
	return execAll(ctx, tx, []string{
		`ALTER TABLE bank_accounts ADD COLUMN IF NOT EXISTS bank text COLLATE "C"`,
		`CREATE INDEX IF NOT EXISTS idx_bank_accounts_bank_trgm ON bank_accounts USING gin (bank public.gin_trgm_ops)`,
		`DROP INDEX IF EXISTS idx_bank_accounts_ifsc_code`,
		`ALTER TABLE bank_accounts DROP CONSTRAINT IF EXISTS fk_bank_accounts_ifsc_code`,
		`ALTER TABLE bank_accounts DROP COLUMN IF EXISTS ifsc_code`,
	})
}

func execAll(ctx context.Context, tx pgx.Tx, statements []string) error {
	for _, stmt := range statements {
		if _, err := tx.Exec(ctx, stmt); err != nil {
			return err
		}
	}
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
