package lib

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/lariv-in/lariv/core"
	migration "github.com/lariv-in/lariv/plugins/migration/lib"
)

func installMigration(app *core.App) error {
	migrations, ok := app.GetItem[*map[string][]migration.Migration]("migrations")
	if !ok {
		return errors.New("migrations not found in the app bus; is lariv.migration installed?")
	}
	(*migrations)["users"] = append((*migrations)["users"], migration.Migration{
		Name:    "create_users",
		Version: 1,
		Up:      createUsersUp,
		Down:    createUsersDown,
	})
	return nil
}

func createUsersUp(ctx context.Context, tx pgx.Tx) error {
	// pgx Exec uses the extended protocol and rejects more than one statement.
	// search_path during Up is only the users schema, so the trigram opclass is schema-qualified.
	statements := []string{
		`CREATE EXTENSION IF NOT EXISTS pg_trgm WITH SCHEMA public`,
		`CREATE TABLE users (
			id bigserial PRIMARY KEY,
			created_at timestamptz,
			updated_at timestamptz,
			name text NOT NULL,
			email text UNIQUE,
			phone text NOT NULL DEFAULT '' UNIQUE,
			role text NOT NULL,
			password bytea,
			password_salt bytea,
			timezone text NOT NULL DEFAULT 'Asia/Kolkata',
			last_login_time timestamptz
		)`,
		`CREATE INDEX users_email_trgm ON users USING gin (email public.gin_trgm_ops)`,
	}
	for _, statement := range statements {
		if _, err := tx.Exec(ctx, statement); err != nil {
			return err
		}
	}
	return nil
}

func createUsersDown(ctx context.Context, tx pgx.Tx) error {
	_, err := tx.Exec(ctx, `DROP TABLE IF EXISTS users`)
	return err
}
