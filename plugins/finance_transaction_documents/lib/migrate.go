package lib

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/lariv-in/lariv/core"
	migration "github.com/lariv-in/lariv/plugins/migration/lib"
)

const migrationPlugin = "finance_transaction_documents"

func registerMigrations(app *core.App) error {
	reg, ok := app.GetItem[*migration.Registry]("migrations")
	if !ok || reg == nil {
		return nil
	}
	reg.Add(migrationPlugin, migration.Migration{
		Name:    "initial_schema",
		Version: 1,
		Up: func(ctx context.Context, tx pgx.Tx) error {
			for _, q := range []string{
				`CREATE TABLE transaction_documents (
					id bigserial PRIMARY KEY,
					created_at timestamptz NOT NULL DEFAULT now(),
					updated_at timestamptz NOT NULL DEFAULT now(),
					custom_source_doc_id bigint NOT NULL REFERENCES finance_accounts.custom_source_docs(id) ON UPDATE CASCADE ON DELETE CASCADE,
					document_id bigint NOT NULL REFERENCES documents.documents(id) ON UPDATE CASCADE ON DELETE CASCADE,
					UNIQUE (custom_source_doc_id, document_id)
				)`,
				`CREATE INDEX idx_tx_docs_custom_source_doc_id ON transaction_documents (custom_source_doc_id)`,
				`CREATE INDEX idx_tx_docs_document_id ON transaction_documents (document_id)`,
				`CREATE TABLE transaction_template_document_templates (
					id bigserial PRIMARY KEY,
					created_at timestamptz NOT NULL DEFAULT now(),
					updated_at timestamptz NOT NULL DEFAULT now(),
					custom_source_doc_template_id bigint NOT NULL REFERENCES finance_accounts.custom_source_doc_templates(id) ON UPDATE CASCADE ON DELETE CASCADE,
					document_template_id bigint NOT NULL REFERENCES documents.document_templates(id) ON UPDATE CASCADE ON DELETE CASCADE,
					UNIQUE (custom_source_doc_template_id)
				)`,
				`CREATE INDEX idx_tx_tpl_doc_tpl_custom_tpl_id ON transaction_template_document_templates (custom_source_doc_template_id)`,
				`CREATE INDEX idx_tx_tpl_doc_tpl_doc_tpl_id ON transaction_template_document_templates (document_template_id)`,
			} {
				if _, err := tx.Exec(ctx, q); err != nil {
					return err
				}
			}
			return nil
		},
		Down: func(ctx context.Context, tx pgx.Tx) error {
			for _, q := range []string{
				`DROP TABLE IF EXISTS transaction_template_document_templates`,
				`DROP TABLE IF EXISTS transaction_documents`,
			} {
				if _, err := tx.Exec(ctx, q); err != nil {
					return err
				}
			}
			return nil
		},
	})
	return nil
}
