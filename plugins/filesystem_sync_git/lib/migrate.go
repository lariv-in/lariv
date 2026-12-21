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
		return errors.New("migrations registry not found; is lariv.migration installed?")
	}
	registry.Add("filesystem_sync_git", migration.Migration{
		Name:    "create_filesystem_git_syncs",
		Version: 1,
		Up:      createGitSyncsUp,
		Down:    createGitSyncsDown,
	})
	return nil
}

func createGitSyncsUp(ctx context.Context, tx pgx.Tx) error {
	statements := []string{
		`CREATE EXTENSION IF NOT EXISTS pg_trgm WITH SCHEMA public`,
		`CREATE TABLE filesystem_git_syncs (
			directory_vnode_id bigint PRIMARY KEY REFERENCES filesystem.filesystem_nodes(id) ON UPDATE CASCADE ON DELETE RESTRICT,
			created_at timestamptz NOT NULL DEFAULT now(),
			updated_at timestamptz NOT NULL DEFAULT now(),
			git_url text NOT NULL,
			git_identifier text NOT NULL,
			last_synced_commit_hash text,
			subpath text NOT NULL DEFAULT ''
		)`,
		`CREATE INDEX idx_filesystem_git_syncs_url_trgm ON filesystem_git_syncs USING gin (git_url public.gin_trgm_ops)`,
	}
	for _, stmt := range statements {
		if _, err := tx.Exec(ctx, stmt); err != nil {
			return err
		}
	}
	return nil
}

func createGitSyncsDown(ctx context.Context, tx pgx.Tx) error {
	_, err := tx.Exec(ctx, `DROP TABLE IF EXISTS filesystem_git_syncs`)
	return err
}
