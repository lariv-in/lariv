package lib

import (
	"errors"
	"time"

	"github.com/lariv-in/lariv/core"
	pgdb "github.com/lariv-in/lariv/plugins/pgdb/lib"
)

// Document is one row of documents.documents.
type Document struct {
	ID             int64
	CreatedAt      *time.Time
	UpdatedAt      *time.Time
	DocumentNumber string
	IssuedDate     *time.Time
	Content        string
}

// DocumentRevision is one row of documents.document_revisions.
type DocumentRevision struct {
	ID             int64
	DocumentID     int64
	CreatedAt      *time.Time
	CreatedBy      *int64
	Source         string
	DocumentNumber string
	IssuedDate     *time.Time
	Content        string
}

// Preferences is the singleton row (id = 1) of documents.document_preferences.
type Preferences struct {
	ID                   int64
	CreatedAt            *time.Time
	UpdatedAt            *time.Time
	DocumentNumberFormat string
	HTMLTemplate         string
}

func documentModel(app *core.App) (*pgdb.Model, error) {
	model, ok := app.GetItem[*pgdb.Model]("models", "documents", "document")
	if !ok || model == nil {
		return nil, errors.New("document model not found")
	}
	return model, nil
}

func installModels(app *core.App) {
	docID := &pgdb.Field[int64]{Column: "id", Required: true, HasDef: true}
	docCreated := &pgdb.Field[*time.Time]{Column: "created_at"}
	docUpdated := &pgdb.Field[*time.Time]{Column: "updated_at"}
	docNumber := &pgdb.Field[string]{Column: "document_number", Required: true}
	docIssued := &pgdb.Field[*time.Time]{Column: "issued_date"}
	docContent := &pgdb.Field[string]{Column: "content", HasDef: true}
	app.SetItem(&pgdb.Model{
		Schema:             "documents",
		Table:              "documents",
		DefaultSearchField: "document_number",
		Fields: []pgdb.ModelField{
			docID,
			docCreated,
			docUpdated,
			docNumber,
			docIssued,
			docContent,
		},
	}, "models", "documents", "document")

	prefID := &pgdb.Field[int64]{Column: "id", Required: true, HasDef: true}
	prefCreated := &pgdb.Field[*time.Time]{Column: "created_at"}
	prefUpdated := &pgdb.Field[*time.Time]{Column: "updated_at"}
	prefNumFormat := &pgdb.Field[*string]{Column: "document_number_format"}
	prefTemplate := &pgdb.Field[*string]{Column: "html_template"}
	app.SetItem(&pgdb.Model{
		Schema:             "documents",
		Table:              "document_preferences",
		DefaultSearchField: "html_template",
		Fields: []pgdb.ModelField{
			prefID,
			prefCreated,
			prefUpdated,
			prefNumFormat,
			prefTemplate,
		},
	}, "models", "documents", "preferences")

	revID := &pgdb.Field[int64]{Column: "id", Required: true, HasDef: true}
	revDocID := &pgdb.Field[int64]{Column: "document_id", Required: true}
	revCreated := &pgdb.Field[*time.Time]{Column: "created_at", HasDef: true}
	revCreatedBy := &pgdb.Field[*int64]{Column: "created_by"}
	revSource := &pgdb.Field[string]{Column: "source", Required: true}
	revNumber := &pgdb.Field[string]{Column: "document_number", Required: true}
	revIssued := &pgdb.Field[*time.Time]{Column: "issued_date"}
	revContent := &pgdb.Field[string]{Column: "content", HasDef: true}
	app.SetItem(&pgdb.Model{
		Schema:             "documents",
		Table:              "document_revisions",
		DefaultSearchField: "document_number",
		Fields: []pgdb.ModelField{
			revID,
			revDocID,
			revCreated,
			revCreatedBy,
			revSource,
			revNumber,
			revIssued,
			revContent,
		},
	}, "models", "documents", "document_revision")
}
