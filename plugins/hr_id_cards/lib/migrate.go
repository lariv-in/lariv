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
	registry.Add("hr_id_cards", migration.Migration{
		Name:    "create_hr_id_cards",
		Version: 1,
		Up: func(ctx context.Context, tx pgx.Tx) error {
			stmts := []string{
				`CREATE SCHEMA IF NOT EXISTS hr_id_cards`,
				`CREATE TABLE IF NOT EXISTS hr_id_cards.hr_id_card_preferences (
					id bigint PRIMARY KEY,
					created_at timestamptz,
					updated_at timestamptz,
					card_template text,
					layout_template text,
					signing_key text
				)`,
			}
			for _, stmt := range stmts {
				if _, err := tx.Exec(ctx, stmt); err != nil {
					return err
				}
			}
			return nil
		},
		Down: func(ctx context.Context, tx pgx.Tx) error {
			_, err := tx.Exec(ctx, `DROP TABLE IF EXISTS hr_id_cards.hr_id_card_preferences`)
			return err
		},
	})
	registry.Add("hr_id_cards", migration.Migration{
		Name:    "add_signing_key_to_hr_id_card_preferences",
		Version: 2,
		Up: func(ctx context.Context, tx pgx.Tx) error {
			_, err := tx.Exec(ctx, `ALTER TABLE hr_id_cards.hr_id_card_preferences ADD COLUMN IF NOT EXISTS signing_key text`)
			return err
		},
		Down: func(ctx context.Context, tx pgx.Tx) error {
			_, err := tx.Exec(ctx, `ALTER TABLE hr_id_cards.hr_id_card_preferences DROP COLUMN IF EXISTS signing_key`)
			return err
		},
	})
	registry.Add("hr_id_cards", migration.Migration{
		Name:    "add_signature_vnode_id_to_hr_id_card_preferences",
		Version: 3,
		Up: func(ctx context.Context, tx pgx.Tx) error {
			stmts := []string{
				`ALTER TABLE hr_id_cards.hr_id_card_preferences ADD COLUMN IF NOT EXISTS signature_vnode_id bigint REFERENCES filesystem.filesystem_nodes(id) ON DELETE SET NULL`,
				`CREATE INDEX IF NOT EXISTS idx_hr_id_card_preferences_signature_vnode_id ON hr_id_cards.hr_id_card_preferences (signature_vnode_id)`,
			}
			for _, stmt := range stmts {
				if _, err := tx.Exec(ctx, stmt); err != nil {
					return err
				}
			}
			return nil
		},
		Down: func(ctx context.Context, tx pgx.Tx) error {
			_, err := tx.Exec(ctx, `ALTER TABLE hr_id_cards.hr_id_card_preferences DROP COLUMN IF EXISTS signature_vnode_id`)
			return err
		},
	})
	return nil
}
