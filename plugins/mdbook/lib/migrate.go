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
	registry.Add("mdbook", migration.Migration{
		Name:    "create_mdbook_preferences",
		Version: 1,
		Up:      createPrefsUp,
		Down:    createPrefsDown,
	})
	return nil
}

func createPrefsUp(ctx context.Context, tx pgx.Tx) error {
	statements := []string{
		`CREATE TABLE mdbook_preferences (
			id bigint PRIMARY KEY CHECK (id = 1),
			created_at timestamptz NOT NULL DEFAULT now(),
			updated_at timestamptz NOT NULL DEFAULT now(),
			source_vnode_id bigint NOT NULL REFERENCES filesystem.filesystem_nodes(id) ON UPDATE CASCADE ON DELETE RESTRICT,
			output_vnode_id bigint NOT NULL REFERENCES filesystem.filesystem_nodes(id) ON UPDATE CASCADE ON DELETE RESTRICT,
			url_prefix text NOT NULL DEFAULT '/book',
			build_on_serve boolean NOT NULL DEFAULT true
		)`,
	}
	for _, stmt := range statements {
		if _, err := tx.Exec(ctx, stmt); err != nil {
			return err
		}
	}
	return nil
}

func createPrefsDown(ctx context.Context, tx pgx.Tx) error {
	_, err := tx.Exec(ctx, `DROP TABLE IF EXISTS mdbook_preferences`)
	return err
}
