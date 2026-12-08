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
