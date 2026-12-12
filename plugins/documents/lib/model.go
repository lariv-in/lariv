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
	RevisionNumber string
	IssuedDate     *time.Time
	Content        string
	LuaScript      string
	TagIDs         []int64
}

// DocumentRevision is one row of documents.document_revisions.
type DocumentRevision struct {
	ID             int64
	DocumentID     int64
	CreatedAt      *time.Time
	CreatedBy      *int64
	Source         string
	DocumentNumber string
	RevisionNumber string
	IssuedDate     *time.Time
	Content        string
	LuaScript      string
}

// DocumentTag is one row of documents.document_tags.
type DocumentTag struct {
	ID        int64
	CreatedAt *time.Time
	UpdatedAt *time.Time
	Name      string
	Color     int32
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

func documentTagModel(app *core.App) (*pgdb.Model, error) {
	model, ok := app.GetItem[*pgdb.Model]("models", "documents", "document_tag")
	if !ok || model == nil {
		return nil, errors.New("document tag model not found")
	}
	return model, nil
}

func installModels(app *core.App) {
	tagID := &pgdb.Field[int64]{Column: "id", Required: true, HasDef: true}
	tagCreated := &pgdb.Field[*time.Time]{Column: "created_at"}
	tagUpdated := &pgdb.Field[*time.Time]{Column: "updated_at"}
	tagName := &pgdb.Field[string]{Column: "name", Required: true}
	tagColor := &pgdb.Field[int32]{Column: "color", HasDef: true}
	tagModel := &pgdb.Model{
		Schema:             "documents",
		Table:              "document_tags",
		DefaultSearchField: "name",
		Fields: []pgdb.ModelField{
			tagID,
			tagCreated,
			tagUpdated,
			tagName,
			tagColor,
		},
	}
	app.SetItem(tagModel, "models", "documents", "document_tag")

	linkDocID := &pgdb.Field[int64]{Column: "document_id", Required: true}
	linkTagID := &pgdb.Field[int64]{Column: "tag_id", Required: true}
	linkModel := &pgdb.Model{
		Schema: "documents",
		Table:  "document_tag_links",
		Fields: []pgdb.ModelField{linkDocID, linkTagID},
	}

	docID := &pgdb.Field[int64]{
		Column:   "id",
		Required: true,
		HasDef:   true,
		ConstraintList: []pgdb.Constraint{
			pgdb.ManyToMany{
				ConstraintName: "tags",
				Through:        linkModel,
				ThroughLocal:   linkDocID,
				ThroughRemote:  linkTagID,
				Remote:         tagModel,
				RemoteField:    tagID,
			},
		},
	}
	docCreated := &pgdb.Field[*time.Time]{Column: "created_at"}
	docUpdated := &pgdb.Field[*time.Time]{Column: "updated_at"}
	docNumber := &pgdb.Field[string]{Column: "document_number", Required: true}
	docRevisionNumber := &pgdb.Field[string]{Column: "revision_number", HasDef: true}
	docIssued := &pgdb.Field[*time.Time]{Column: "issued_date"}
	docContent := &pgdb.Field[string]{Column: "content", HasDef: true}
	docLuaScript := &pgdb.Field[string]{Column: "lua_script", HasDef: true}
	app.SetItem(&pgdb.Model{
		Schema:             "documents",
		Table:              "documents",
		DefaultSearchField: "document_number",
		Fields: []pgdb.ModelField{
			docID,
			docCreated,
			docUpdated,
			docNumber,
			docRevisionNumber,
			docIssued,
			docContent,
			docLuaScript,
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
	revRevisionNumber := &pgdb.Field[string]{Column: "revision_number", HasDef: true}
	revIssued := &pgdb.Field[*time.Time]{Column: "issued_date"}
	revContent := &pgdb.Field[string]{Column: "content", HasDef: true}
	revLuaScript := &pgdb.Field[string]{Column: "lua_script", HasDef: true}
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
			revRevisionNumber,
			revIssued,
			revContent,
			revLuaScript,
		},
	}, "models", "documents", "document_revision")
}
