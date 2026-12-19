package lib

import (
	"time"

	"github.com/lariv-in/lariv/core"
	pgdb "github.com/lariv-in/lariv/plugins/pgdb/lib"
)

const busNamespace = "finance_transaction_documents"

// TransactionDocument links a finance_accounts custom source document (transaction)
// to a documents.documents record in a many-to-many join row.
type TransactionDocument struct {
	ID                int64
	CreatedAt         time.Time
	UpdatedAt         time.Time
	CustomSourceDocID int64
	DocumentID        int64
}

// TransactionTemplateDocumentTemplate links a finance_accounts transaction template
// to at most one documents.document_templates record (UNIQUE on CustomSourceDocTemplateID).
type TransactionTemplateDocumentTemplate struct {
	ID                        int64
	CreatedAt                 time.Time
	UpdatedAt                 time.Time
	CustomSourceDocTemplateID int64
	DocumentTemplateID        int64
}

// LinkedRecord is a display projection for a linked document, transaction, or template row.
type LinkedRecord struct {
	ID    int64
	Label string
	// Sub holds optional secondary text (such as a document name or template remarks).
	Sub  string
	Href string
}

func registerModels(app *core.App) {
	txDoc := &pgdb.Model{
		Schema: "finance_transaction_documents",
		Table:  "transaction_documents",
		Fields: []pgdb.ModelField{
			&pgdb.Field[int64]{Column: "id", Required: true, HasDef: true},
			&pgdb.Field[time.Time]{Column: "created_at"},
			&pgdb.Field[time.Time]{Column: "updated_at"},
			&pgdb.Field[int64]{Column: "custom_source_doc_id"},
			&pgdb.Field[int64]{Column: "document_id"},
		},
	}
	txTplDocTpl := &pgdb.Model{
		Schema: "finance_transaction_documents",
		Table:  "transaction_template_document_templates",
		Fields: []pgdb.ModelField{
			&pgdb.Field[int64]{Column: "id", Required: true, HasDef: true},
			&pgdb.Field[time.Time]{Column: "created_at"},
			&pgdb.Field[time.Time]{Column: "updated_at"},
			&pgdb.Field[int64]{Column: "custom_source_doc_template_id"},
			&pgdb.Field[int64]{Column: "document_template_id"},
		},
	}
	app.SetItem(txDoc, "models", busNamespace, "transaction_document")
	app.SetItem(txTplDocTpl, "models", busNamespace, "transaction_template_document_template")
}
