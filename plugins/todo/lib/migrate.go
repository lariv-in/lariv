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
	registry.Add("todo", migration.Migration{
		Name:    "create_todo",
		Version: 1,
		Up:      createTodoUp,
		Down:    createTodoDown,
	})
	return nil
}

func createTodoUp(ctx context.Context, tx pgx.Tx) error {
	// search_path during Up is only the todo schema, so public and users are qualified.
	statements := []string{
		`CREATE EXTENSION IF NOT EXISTS pg_trgm WITH SCHEMA public`,
		`CREATE TABLE todo_pages (
			id bigserial PRIMARY KEY,
			created_at timestamptz,
			updated_at timestamptz,
			title text NOT NULL,
			created_by_id bigint NOT NULL REFERENCES users.users(id) ON DELETE CASCADE
		)`,
		`CREATE INDEX idx_todo_pages_created_by_id ON todo_pages (created_by_id)`,
		`CREATE INDEX todo_pages_title_trgm ON todo_pages USING gin (title public.gin_trgm_ops)`,
		`CREATE TABLE todos (
			id bigserial PRIMARY KEY,
			created_at timestamptz,
			updated_at timestamptz,
			user_id bigint NOT NULL REFERENCES users.users(id) ON DELETE CASCADE,
			checked boolean NOT NULL DEFAULT false,
			title text NOT NULL,
			title_rev bigint NOT NULL DEFAULT 0,
			client_id text UNIQUE,
			todo_page_id bigint NOT NULL REFERENCES todo_pages(id) ON DELETE CASCADE,
			sort_order bigint NOT NULL DEFAULT 0
		)`,
		`CREATE INDEX idx_todos_user_id ON todos (user_id)`,
		`CREATE INDEX idx_todos_page_sort_order ON todos (todo_page_id, sort_order)`,
	}
	for _, stmt := range statements {
		if _, err := tx.Exec(ctx, stmt); err != nil {
			return err
		}
	}
	return nil
}

func createTodoDown(ctx context.Context, tx pgx.Tx) error {
	statements := []string{
		`DROP TABLE IF EXISTS todos`,
		`DROP TABLE IF EXISTS todo_pages`,
	}
	for _, stmt := range statements {
		if _, err := tx.Exec(ctx, stmt); err != nil {
			return err
		}
	}
	return nil
}
