package lib

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/lariv-in/lariv/core"
	migration "github.com/lariv-in/lariv/plugins/migration/lib"
)

// installMigration adds the filesystem schema to the migration registry. The registry runs
// plugins in registration order, and this plugin depends on lariv.users, so users.users
// exists before the owner foreign key below is created.
func installMigration(app *core.App) error {
	registry, ok := app.GetItem[*migration.Registry]("migrations")
	if !ok || registry == nil {
		return errors.New("migrations not found in the app bus; is lariv.migration installed?")
	}
	registry.Add("filesystem", migration.Migration{
		Name:    "create_filesystem",
		Version: 1,
		Up:      createFilesystemUp,
		Down:    createFilesystemDown,
	})
	registry.Add("filesystem", migration.Migration{
		Name:    "add_size_bytes",
		Version: 2,
		Up:      addSizeBytesUp,
		Down:    addSizeBytesDown,
	})
	return nil
}

// decodeLabelSQL is the SQL twin of DecodeLabel. It is IMMUTABLE so it can back an index.
// It is created in the plugin schema, so the search_path is the plugin schema during Up.
// Ltree functions are schema-qualified, because only the plugin schema is on the search_path.
const decodeLabelSQL = `CREATE OR REPLACE FUNCTION decode_label(p public.ltree) RETURNS text
LANGUAGE plpgsql IMMUTABLE STRICT AS $$
DECLARE
  s text := public.subpath(p, public.nlevel(p) - 1)::text;
  out bytea := ''::bytea;
  i int := 1;
  n int := length(s);
  c text;
BEGIN
  WHILE i <= n LOOP
    c := substr(s, i, 1);
    IF c = '_' THEN
      out := out || decode(substr(s, i + 1, 2), 'hex');
      i := i + 3;
    ELSE
      out := out || convert_to(c, 'UTF8');
      i := i + 1;
    END IF;
  END LOOP;
  RETURN convert_from(out, 'UTF8');
END $$`

func createFilesystemUp(ctx context.Context, tx pgx.Tx) error {
	statements := []string{
		`CREATE EXTENSION IF NOT EXISTS ltree WITH SCHEMA public`,
		`CREATE EXTENSION IF NOT EXISTS pg_trgm WITH SCHEMA public`,
		decodeLabelSQL,
		`CREATE TABLE filesystem_nodes (
			id bigserial PRIMARY KEY,
			created_at timestamptz NOT NULL DEFAULT now(),
			updated_at timestamptz NOT NULL DEFAULT now(),
			path public.ltree NOT NULL,
			is_directory boolean NOT NULL,
			file_path text NOT NULL DEFAULT '',
			owner_id bigint REFERENCES users.users(id) ON DELETE SET NULL,
			role text,
			permissions integer NOT NULL
		)`,
		`CREATE UNIQUE INDEX filesystem_nodes_path_key ON filesystem_nodes (path)`,
		`CREATE INDEX filesystem_nodes_path_gist ON filesystem_nodes USING gist (path)`,
		`CREATE INDEX filesystem_nodes_owner_id ON filesystem_nodes (owner_id)`,
		`CREATE INDEX filesystem_nodes_name_trgm ON filesystem_nodes USING gin (decode_label(path) public.gin_trgm_ops)`,
		`CREATE TABLE filesystem_preferences (
			id bigserial PRIMARY KEY,
			created_at timestamptz NOT NULL DEFAULT now(),
			updated_at timestamptz NOT NULL DEFAULT now(),
			owner_id bigint REFERENCES users.users(id) ON DELETE SET NULL,
			role text,
			permissions integer NOT NULL
		)`,
		fmt.Sprintf(`INSERT INTO filesystem_preferences (id, created_at, updated_at, owner_id, role, permissions)
			VALUES (%d, now(), now(), NULL, NULL, %d)`, rootPreferenceID, Legacy()),
	}
	for _, statement := range statements {
		if _, err := tx.Exec(ctx, statement); err != nil {
			return err
		}
	}
	return nil
}

func createFilesystemDown(ctx context.Context, tx pgx.Tx) error {
	statements := []string{
		`DROP TABLE IF EXISTS filesystem_preferences`,
		`DROP TABLE IF EXISTS filesystem_nodes`,
		`DROP FUNCTION IF EXISTS decode_label(public.ltree)`,
	}
	for _, statement := range statements {
		if _, err := tx.Exec(ctx, statement); err != nil {
			return err
		}
	}
	return nil
}

// addSizeBytesUp adds the size cache to filesystem_nodes. Existing rows start uncached, and each
// one is filled from the Filestore on first read. The migration itself never reads the Filestore.
func addSizeBytesUp(ctx context.Context, tx pgx.Tx) error {
	statements := []string{
		`ALTER TABLE filesystem_nodes ADD COLUMN size_bytes bigint`,
		`CREATE INDEX filesystem_nodes_size_uncached ON filesystem_nodes (id) WHERE NOT is_directory AND size_bytes IS NULL`,
	}
	for _, statement := range statements {
		if _, err := tx.Exec(ctx, statement); err != nil {
			return err
		}
	}
	return nil
}

func addSizeBytesDown(ctx context.Context, tx pgx.Tx) error {
	statements := []string{
		`DROP INDEX IF EXISTS filesystem_nodes_size_uncached`,
		`ALTER TABLE filesystem_nodes DROP COLUMN IF EXISTS size_bytes`,
	}
	for _, statement := range statements {
		if _, err := tx.Exec(ctx, statement); err != nil {
			return err
		}
	}
	return nil
}
