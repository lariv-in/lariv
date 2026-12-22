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
	registry.Add("website", migration.Migration{
		Name:    "create_website",
		Version: 1,
		Up:      createWebsiteUp,
		Down:    createWebsiteDown,
	})
	registry.Add("website", migration.Migration{
		Name:    "add_directory_routes",
		Version: 2,
		Up:      addDirectoryRoutesUp,
		Down:    addDirectoryRoutesDown,
	})
	return nil
}

// pathToLtreeSQL defines website.path_to_ltree(text) for the stored generated ltree_path column.
// It normalizes slashes/hyphens, strips non-label characters, and falls back to 'root' on errors
// so wildcard or punctuated route paths never fail INSERT/UPDATE.
const pathToLtreeSQL = `CREATE OR REPLACE FUNCTION path_to_ltree(p text) RETURNS public.ltree AS $$
DECLARE
    cleaned text;
BEGIN
    cleaned := trim(both '/' from p);
    IF cleaned = '' THEN
        RETURN 'root'::public.ltree;
    END IF;
    cleaned := replace(replace(cleaned, '/', '.'), '-', '_');
    cleaned := regexp_replace(cleaned, '[^a-zA-Z0-9_\.]', '', 'g');
    cleaned := regexp_replace(cleaned, '\.\.', '.', 'g');
    cleaned := trim(both '.' from cleaned);
    IF cleaned = '' THEN
        RETURN 'root'::public.ltree;
    END IF;
    RETURN cleaned::public.ltree;
EXCEPTION WHEN OTHERS THEN
    RETURN 'root'::public.ltree;
END;
$$ LANGUAGE plpgsql IMMUTABLE SET search_path = public`

func createWebsiteUp(ctx context.Context, tx pgx.Tx) error {
	statements := []string{
		`CREATE EXTENSION IF NOT EXISTS ltree WITH SCHEMA public`,
		`CREATE EXTENSION IF NOT EXISTS pg_trgm WITH SCHEMA public`,
		pathToLtreeSQL,
		`CREATE TABLE db_routes (
			id bigserial PRIMARY KEY,
			created_at timestamptz NOT NULL DEFAULT now(),
			updated_at timestamptz NOT NULL DEFAULT now(),
			path text NOT NULL UNIQUE,
			ltree_path public.ltree GENERATED ALWAYS AS (website.path_to_ltree(path)) STORED,
			page_id bigint NOT NULL REFERENCES filesystem.filesystem_nodes(id) ON DELETE RESTRICT,
			is_active boolean NOT NULL DEFAULT true,
			theme varchar(128) NOT NULL DEFAULT '',
			grapes_project text
		)`,
		`CREATE INDEX db_routes_ltree_path_idx ON db_routes (ltree_path)`,
		`CREATE INDEX db_routes_ltree_path_gist ON db_routes USING gist (ltree_path)`,
		`CREATE INDEX db_routes_path_trgm ON db_routes USING gin (path public.gin_trgm_ops)`,
		`CREATE INDEX db_routes_page_id ON db_routes (page_id)`,
		`CREATE TABLE route_references (
			db_route_id bigint NOT NULL REFERENCES db_routes(id) ON DELETE CASCADE,
			v_node_id bigint NOT NULL REFERENCES filesystem.filesystem_nodes(id) ON DELETE CASCADE,
			PRIMARY KEY (db_route_id, v_node_id)
		)`,
		`CREATE INDEX route_references_v_node_id ON route_references (v_node_id)`,
		`CREATE TABLE website_preferences (
			id bigserial PRIMARY KEY,
			created_at timestamptz NOT NULL DEFAULT now(),
			updated_at timestamptz NOT NULL DEFAULT now(),
			custom_theme_css_vnode_id bigint REFERENCES filesystem.filesystem_nodes(id) ON DELETE SET NULL,
			custom_theme_js_vnode_id bigint REFERENCES filesystem.filesystem_nodes(id) ON DELETE SET NULL
		)`,
		`INSERT INTO website_preferences (id) VALUES (1) ON CONFLICT (id) DO NOTHING`,
	}
	for _, stmt := range statements {
		if _, err := tx.Exec(ctx, stmt); err != nil {
			return err
		}
	}
	return nil
}

func createWebsiteDown(ctx context.Context, tx pgx.Tx) error {
	statements := []string{
		`DROP TABLE IF EXISTS website_preferences`,
		`DROP TABLE IF EXISTS route_references`,
		`DROP TABLE IF EXISTS db_routes`,
		`DROP FUNCTION IF EXISTS path_to_ltree(text)`,
	}
	for _, stmt := range statements {
		if _, err := tx.Exec(ctx, stmt); err != nil {
			return err
		}
	}
	return nil
}

func addDirectoryRoutesUp(ctx context.Context, tx pgx.Tx) error {
	statements := []string{
		`ALTER TABLE db_routes
			ADD COLUMN route_type varchar(32) NOT NULL DEFAULT 'page'
				CHECK (route_type IN ('page', 'directory')),
			ADD COLUMN index_vnode_id bigint
				REFERENCES filesystem.filesystem_nodes(id) ON DELETE SET NULL,
			ADD COLUMN spa_mode boolean NOT NULL DEFAULT false,
			ADD COLUMN pretty_urls boolean NOT NULL DEFAULT true`,
		`CREATE INDEX db_routes_index_vnode_id ON db_routes (index_vnode_id) WHERE index_vnode_id IS NOT NULL`,
	}
	for _, stmt := range statements {
		if _, err := tx.Exec(ctx, stmt); err != nil {
			return err
		}
	}
	return nil
}

func addDirectoryRoutesDown(ctx context.Context, tx pgx.Tx) error {
	statements := []string{
		`DROP INDEX IF EXISTS db_routes_index_vnode_id`,
		`ALTER TABLE db_routes
			DROP COLUMN IF EXISTS pretty_urls,
			DROP COLUMN IF EXISTS spa_mode,
			DROP COLUMN IF EXISTS index_vnode_id,
			DROP COLUMN IF EXISTS route_type`,
	}
	for _, stmt := range statements {
		if _, err := tx.Exec(ctx, stmt); err != nil {
			return err
		}
	}
	return nil
}
