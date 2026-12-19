package lib

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/lariv-in/lariv/core"
	migration "github.com/lariv-in/lariv/plugins/migration/lib"
)

// installMigration registers the 11 ordered schema migrations under the "documents" namespace.
func installMigration(app *core.App) error {
	registry, ok := app.GetItem[*migration.Registry]("migrations")
	if !ok || registry == nil {
		return errors.New("migrations not found in the app bus; is lariv.migration installed?")
	}
	registry.Add("documents", migration.Migration{
		Name:    "create_documents",
		Version: 1,
		Up:      createDocumentsUp,
		Down:    createDocumentsDown,
	})
	registry.Add("documents", migration.Migration{
		Name:    "add_document_number_format",
		Version: 2,
		Up:      addDocumentNumberFormatUp,
		Down:    addDocumentNumberFormatDown,
	})
	registry.Add("documents", migration.Migration{
		Name:    "add_issued_date",
		Version: 3,
		Up:      addIssuedDateUp,
		Down:    addIssuedDateDown,
	})
	registry.Add("documents", migration.Migration{
		Name:    "add_document_revisions",
		Version: 4,
		Up:      addDocumentRevisionsUp,
		Down:    addDocumentRevisionsDown,
	})
	registry.Add("documents", migration.Migration{
		Name:    "add_lua_script",
		Version: 5,
		Up:      addLuaScriptUp,
		Down:    addLuaScriptDown,
	})
	registry.Add("documents", migration.Migration{
		Name:    "add_document_tags",
		Version: 6,
		Up:      addDocumentTagsUp,
		Down:    addDocumentTagsDown,
	})
	registry.Add("documents", migration.Migration{
		Name:    "add_revision_number",
		Version: 7,
		Up:      addRevisionNumberUp,
		Down:    addRevisionNumberDown,
	})
	registry.Add("documents", migration.Migration{
		Name:    "add_document_templates",
		Version: 8,
		Up:      addDocumentTemplatesUp,
		Down:    addDocumentTemplatesDown,
	})
	registry.Add("documents", migration.Migration{
		Name:    "add_document_name",
		Version: 9,
		Up:      addDocumentNameUp,
		Down:    addDocumentNameDown,
	})
	registry.Add("documents", migration.Migration{
		Name:    "add_permissions",
		Version: 10,
		Up:      addPermissionsUp,
		Down:    addPermissionsDown,
	})
	registry.Add("documents", migration.Migration{
		Name:    "add_template_defaults",
		Version: 11,
		Up:      addTemplateDefaultsUp,
		Down:    addTemplateDefaultsDown,
	})
	return nil
}

func createDocumentsUp(ctx context.Context, tx pgx.Tx) error {
	statements := []string{
		`CREATE EXTENSION IF NOT EXISTS pg_trgm WITH SCHEMA public`,
		`CREATE TABLE documents (
			id bigserial PRIMARY KEY,
			created_at timestamptz,
			updated_at timestamptz,
			document_number text NOT NULL UNIQUE,
			content text NOT NULL DEFAULT ''
		)`,
		`CREATE INDEX documents_document_number_trgm ON documents USING gin (document_number public.gin_trgm_ops)`,
		`CREATE TABLE document_preferences (
			id bigserial PRIMARY KEY,
			created_at timestamptz,
			updated_at timestamptz,
			html_template text
		)`,
	}
	for _, stmt := range statements {
		if _, err := tx.Exec(ctx, stmt); err != nil {
			return err
		}
	}
	return nil
}

func createDocumentsDown(ctx context.Context, tx pgx.Tx) error {
	statements := []string{
		`DROP TABLE IF EXISTS document_preferences`,
		`DROP TABLE IF EXISTS documents`,
	}
	for _, stmt := range statements {
		if _, err := tx.Exec(ctx, stmt); err != nil {
			return err
		}
	}
	return nil
}

func addDocumentNumberFormatUp(ctx context.Context, tx pgx.Tx) error {
	statements := []string{
		`ALTER TABLE document_preferences ADD COLUMN IF NOT EXISTS document_number_format text`,
		`CREATE SEQUENCE IF NOT EXISTS document_number_seq START WITH 1`,
	}
	for _, stmt := range statements {
		if _, err := tx.Exec(ctx, stmt); err != nil {
			return err
		}
	}
	return nil
}

func addDocumentNumberFormatDown(ctx context.Context, tx pgx.Tx) error {
	statements := []string{
		`DROP SEQUENCE IF EXISTS document_number_seq`,
		`ALTER TABLE document_preferences DROP COLUMN IF EXISTS document_number_format`,
	}
	for _, stmt := range statements {
		if _, err := tx.Exec(ctx, stmt); err != nil {
			return err
		}
	}
	return nil
}

func addIssuedDateUp(ctx context.Context, tx pgx.Tx) error {
	_, err := tx.Exec(ctx, `ALTER TABLE documents ADD COLUMN IF NOT EXISTS issued_date date`)
	return err
}

func addIssuedDateDown(ctx context.Context, tx pgx.Tx) error {
	_, err := tx.Exec(ctx, `ALTER TABLE documents DROP COLUMN IF EXISTS issued_date`)
	return err
}

func addDocumentRevisionsUp(ctx context.Context, tx pgx.Tx) error {
	statements := []string{
		`CREATE TABLE IF NOT EXISTS document_revisions (
			id bigserial PRIMARY KEY,
			document_id bigint NOT NULL REFERENCES documents(id) ON DELETE CASCADE,
			created_at timestamptz NOT NULL DEFAULT now(),
			created_by bigint,
			source text NOT NULL,
			document_number text NOT NULL,
			issued_date date,
			content text NOT NULL DEFAULT ''
		)`,
		`CREATE INDEX IF NOT EXISTS document_revisions_doc_created_idx ON document_revisions (document_id, created_at DESC, id DESC)`,
	}
	for _, stmt := range statements {
		if _, err := tx.Exec(ctx, stmt); err != nil {
			return err
		}
	}
	return nil
}

func addDocumentRevisionsDown(ctx context.Context, tx pgx.Tx) error {
	_, err := tx.Exec(ctx, `DROP TABLE IF EXISTS document_revisions`)
	return err
}

func addLuaScriptUp(ctx context.Context, tx pgx.Tx) error {
	statements := []string{
		`ALTER TABLE documents ADD COLUMN IF NOT EXISTS lua_script text NOT NULL DEFAULT ''`,
		`ALTER TABLE document_revisions ADD COLUMN IF NOT EXISTS lua_script text NOT NULL DEFAULT ''`,
	}
	for _, stmt := range statements {
		if _, err := tx.Exec(ctx, stmt); err != nil {
			return err
		}
	}
	return nil
}

func addLuaScriptDown(ctx context.Context, tx pgx.Tx) error {
	statements := []string{
		`ALTER TABLE document_revisions DROP COLUMN IF EXISTS lua_script`,
		`ALTER TABLE documents DROP COLUMN IF EXISTS lua_script`,
	}
	for _, stmt := range statements {
		if _, err := tx.Exec(ctx, stmt); err != nil {
			return err
		}
	}
	return nil
}

func addDocumentTagsUp(ctx context.Context, tx pgx.Tx) error {
	statements := []string{
		`CREATE TABLE IF NOT EXISTS document_tags (
			id bigserial PRIMARY KEY,
			created_at timestamptz,
			updated_at timestamptz,
			name text NOT NULL UNIQUE,
			color integer NOT NULL DEFAULT 6514417
		)`,
		`CREATE TABLE IF NOT EXISTS document_tag_links (
			document_id bigint NOT NULL REFERENCES documents(id) ON DELETE CASCADE ON UPDATE CASCADE,
			tag_id bigint NOT NULL REFERENCES document_tags(id) ON DELETE CASCADE ON UPDATE CASCADE,
			PRIMARY KEY (document_id, tag_id)
		)`,
		`CREATE INDEX IF NOT EXISTS document_tag_links_tag_id_idx ON document_tag_links (tag_id)`,
	}
	for _, stmt := range statements {
		if _, err := tx.Exec(ctx, stmt); err != nil {
			return err
		}
	}
	return nil
}

func addDocumentTagsDown(ctx context.Context, tx pgx.Tx) error {
	statements := []string{
		`DROP TABLE IF EXISTS document_tag_links`,
		`DROP TABLE IF EXISTS document_tags`,
	}
	for _, stmt := range statements {
		if _, err := tx.Exec(ctx, stmt); err != nil {
			return err
		}
	}
	return nil
}

func addRevisionNumberUp(ctx context.Context, tx pgx.Tx) error {
	statements := []string{
		`ALTER TABLE documents ADD COLUMN IF NOT EXISTS revision_number text NOT NULL DEFAULT ''`,
		`ALTER TABLE document_revisions ADD COLUMN IF NOT EXISTS revision_number text NOT NULL DEFAULT ''`,
	}
	for _, stmt := range statements {
		if _, err := tx.Exec(ctx, stmt); err != nil {
			return err
		}
	}
	return nil
}

func addRevisionNumberDown(ctx context.Context, tx pgx.Tx) error {
	statements := []string{
		`ALTER TABLE document_revisions DROP COLUMN IF EXISTS revision_number`,
		`ALTER TABLE documents DROP COLUMN IF EXISTS revision_number`,
	}
	for _, stmt := range statements {
		if _, err := tx.Exec(ctx, stmt); err != nil {
			return err
		}
	}
	return nil
}

func addDocumentTemplatesUp(ctx context.Context, tx pgx.Tx) error {
	statements := []string{
		`CREATE TABLE IF NOT EXISTS document_templates (
			id bigserial PRIMARY KEY,
			created_at timestamptz,
			updated_at timestamptz,
			name text NOT NULL UNIQUE,
			document_number_format text,
			html_template text
		)`,
		`CREATE TABLE IF NOT EXISTS document_template_tag_links (
			template_id bigint NOT NULL REFERENCES document_templates(id) ON DELETE CASCADE ON UPDATE CASCADE,
			tag_id bigint NOT NULL REFERENCES document_tags(id) ON DELETE CASCADE ON UPDATE CASCADE,
			PRIMARY KEY (template_id, tag_id)
		)`,
		`CREATE INDEX IF NOT EXISTS document_template_tag_links_tag_id_idx ON document_template_tag_links (tag_id)`,
		`ALTER TABLE documents ADD COLUMN IF NOT EXISTS template_id bigint REFERENCES document_templates(id) ON DELETE SET NULL ON UPDATE CASCADE`,
		`CREATE INDEX IF NOT EXISTS documents_template_id_idx ON documents (template_id)`,
		`ALTER TABLE document_preferences ADD COLUMN IF NOT EXISTS default_template_id bigint REFERENCES document_templates(id) ON DELETE SET NULL ON UPDATE CASCADE`,
		`WITH migrated AS (
			INSERT INTO document_templates (created_at, updated_at, name, document_number_format, html_template)
			SELECT COALESCE(created_at, now()), COALESCE(updated_at, now()), 'Default', document_number_format, html_template
			FROM document_preferences
			WHERE id = 1
			ON CONFLICT (name) DO NOTHING
			RETURNING id
		)
		UPDATE document_preferences
		SET default_template_id = (SELECT id FROM migrated), updated_at = now()
		WHERE id = 1 AND EXISTS (SELECT 1 FROM migrated)`,
		`ALTER TABLE document_preferences DROP COLUMN IF EXISTS document_number_format`,
		`ALTER TABLE document_preferences DROP COLUMN IF EXISTS html_template`,
	}
	for _, stmt := range statements {
		if _, err := tx.Exec(ctx, stmt); err != nil {
			return err
		}
	}
	return nil
}

func addDocumentTemplatesDown(ctx context.Context, tx pgx.Tx) error {
	statements := []string{
		`ALTER TABLE document_preferences ADD COLUMN IF NOT EXISTS document_number_format text`,
		`ALTER TABLE document_preferences ADD COLUMN IF NOT EXISTS html_template text`,
		`UPDATE document_preferences p
		SET document_number_format = t.document_number_format,
		    html_template = t.html_template
		FROM document_templates t
		WHERE p.id = 1 AND p.default_template_id = t.id`,
		`ALTER TABLE document_preferences DROP COLUMN IF EXISTS default_template_id`,
		`DROP INDEX IF EXISTS documents_template_id_idx`,
		`ALTER TABLE documents DROP COLUMN IF EXISTS template_id`,
		`DROP TABLE IF EXISTS document_template_tag_links`,
		`DROP TABLE IF EXISTS document_templates`,
	}
	for _, stmt := range statements {
		if _, err := tx.Exec(ctx, stmt); err != nil {
			return err
		}
	}
	return nil
}

func addDocumentNameUp(ctx context.Context, tx pgx.Tx) error {
	statements := []string{
		`ALTER TABLE documents ADD COLUMN IF NOT EXISTS name text NOT NULL DEFAULT ''`,
		`ALTER TABLE document_revisions ADD COLUMN IF NOT EXISTS name text NOT NULL DEFAULT ''`,
		`CREATE INDEX IF NOT EXISTS documents_name_trgm ON documents USING gin (name public.gin_trgm_ops)`,
	}
	for _, stmt := range statements {
		if _, err := tx.Exec(ctx, stmt); err != nil {
			return err
		}
	}
	return nil
}

func addDocumentNameDown(ctx context.Context, tx pgx.Tx) error {
	statements := []string{
		`DROP INDEX IF EXISTS documents_name_trgm`,
		`ALTER TABLE document_revisions DROP COLUMN IF EXISTS name`,
		`ALTER TABLE documents DROP COLUMN IF EXISTS name`,
	}
	for _, stmt := range statements {
		if _, err := tx.Exec(ctx, stmt); err != nil {
			return err
		}
	}
	return nil
}

// addPermissionsUp adds owner, role, and access bits. Existing rows become owner-only. A
// document's owner is its creator, taken from the create revision. Templates have no creator
// record, so they have no owner and only a superuser can reach them until one is assigned.
func addPermissionsUp(ctx context.Context, tx pgx.Tx) error {
	statements := []string{
		`ALTER TABLE documents ADD COLUMN IF NOT EXISTS owner_id bigint REFERENCES users.users(id) ON DELETE SET NULL`,
		`ALTER TABLE documents ADD COLUMN IF NOT EXISTS role text`,
		`ALTER TABLE documents ADD COLUMN IF NOT EXISTS permissions integer NOT NULL DEFAULT 7`,
		`ALTER TABLE document_templates ADD COLUMN IF NOT EXISTS owner_id bigint REFERENCES users.users(id) ON DELETE SET NULL`,
		`ALTER TABLE document_templates ADD COLUMN IF NOT EXISTS role text`,
		`ALTER TABLE document_templates ADD COLUMN IF NOT EXISTS permissions integer NOT NULL DEFAULT 7`,
		`ALTER TABLE document_preferences ADD COLUMN IF NOT EXISTS default_document_permissions integer NOT NULL DEFAULT 15`,
		`ALTER TABLE document_preferences ADD COLUMN IF NOT EXISTS default_template_permissions integer NOT NULL DEFAULT 15`,
		`CREATE INDEX IF NOT EXISTS documents_owner_id_idx ON documents (owner_id)`,
		`CREATE INDEX IF NOT EXISTS document_templates_owner_id_idx ON document_templates (owner_id)`,
		`UPDATE documents d SET owner_id = r.created_by
			FROM (SELECT DISTINCT ON (document_id) document_id, created_by
				FROM document_revisions WHERE source = 'create' AND created_by IS NOT NULL
				ORDER BY document_id, id) r
			WHERE r.document_id = d.id
			AND EXISTS (SELECT 1 FROM users.users u WHERE u.id = r.created_by)`,
	}
	for _, stmt := range statements {
		if _, err := tx.Exec(ctx, stmt); err != nil {
			return err
		}
	}
	return nil
}

func addPermissionsDown(ctx context.Context, tx pgx.Tx) error {
	statements := []string{
		`DROP INDEX IF EXISTS document_templates_owner_id_idx`,
		`DROP INDEX IF EXISTS documents_owner_id_idx`,
		`ALTER TABLE document_preferences DROP COLUMN IF EXISTS default_template_permissions`,
		`ALTER TABLE document_preferences DROP COLUMN IF EXISTS default_document_permissions`,
		`ALTER TABLE document_templates DROP COLUMN IF EXISTS permissions, DROP COLUMN IF EXISTS role, DROP COLUMN IF EXISTS owner_id`,
		`ALTER TABLE documents DROP COLUMN IF EXISTS permissions, DROP COLUMN IF EXISTS role, DROP COLUMN IF EXISTS owner_id`,
	}
	for _, stmt := range statements {
		if _, err := tx.Exec(ctx, stmt); err != nil {
			return err
		}
	}
	return nil
}

func addTemplateDefaultsUp(ctx context.Context, tx pgx.Tx) error {
	statements := []string{
		`ALTER TABLE document_templates ADD COLUMN IF NOT EXISTS default_content text NOT NULL DEFAULT ''`,
		`ALTER TABLE document_templates ADD COLUMN IF NOT EXISTS default_lua_script text NOT NULL DEFAULT ''`,
	}
	for _, stmt := range statements {
		if _, err := tx.Exec(ctx, stmt); err != nil {
			return err
		}
	}
	return nil
}

func addTemplateDefaultsDown(ctx context.Context, tx pgx.Tx) error {
	statements := []string{
		`ALTER TABLE document_templates DROP COLUMN IF EXISTS default_lua_script`,
		`ALTER TABLE document_templates DROP COLUMN IF EXISTS default_content`,
	}
	for _, stmt := range statements {
		if _, err := tx.Exec(ctx, stmt); err != nil {
			return err
		}
	}
	return nil
}
