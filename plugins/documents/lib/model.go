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
	Name           string
	RevisionNumber string
	IssuedDate     *time.Time
	Content        string
	LuaScript      string
	TemplateID     *int64
	// TagIDs is populated from documents.document_tag_links by service/handler callers, not scanned from documents.documents.
	TagIDs []int64
	Access
}

// DocumentRevision is one row of documents.document_revisions.
type DocumentRevision struct {
	ID             int64
	DocumentID     int64
	CreatedAt      *time.Time
	CreatedBy      *int64
	Source         string
	DocumentNumber string
	Name           string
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
	// Color is a 24-bit RGB value (0x00rrggbb), formatted with FormatTagColor.
	Color int32
}

// DocumentTemplate is one row of documents.document_templates.
type DocumentTemplate struct {
	ID                   int64
	CreatedAt            *time.Time
	UpdatedAt            *time.Time
	Name                 string
	DocumentNumberFormat string
	HTMLTemplate         string
	DefaultContent       string
	DefaultLuaScript     string
	// TagIDs is populated from documents.document_template_tag_links by findDocumentTemplate and write helpers.
	TagIDs []int64
	Access
}

// Preferences is the singleton row (id = 1) of documents.document_preferences.
type Preferences struct {
	ID                int64
	CreatedAt         *time.Time
	UpdatedAt         *time.Time
	DefaultTemplateID *int64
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

func documentTemplateModel(app *core.App) (*pgdb.Model, error) {
	model, ok := app.GetItem[*pgdb.Model]("models", "documents", "document_template")
	if !ok || model == nil {
		return nil, errors.New("document template model not found")
	}
	return model, nil
}

// installModels registers the five pgdb.Model definitions under models.documents.*.
// Note: document_revision omits the SQL `name` column (migration v9) and preferences
// omits default_document_permissions / default_template_permissions (migration v10);
// store queries read/write those columns directly.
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
	docName := &pgdb.Field[string]{Column: "name", HasDef: true}
	docRevisionNumber := &pgdb.Field[string]{Column: "revision_number", HasDef: true}
	docIssued := &pgdb.Field[*time.Time]{Column: "issued_date"}
	docContent := &pgdb.Field[string]{Column: "content", HasDef: true}
	docLuaScript := &pgdb.Field[string]{Column: "lua_script", HasDef: true}
	docTemplateID := &pgdb.Field[*int64]{Column: "template_id"}
	docOwnerID := &pgdb.Field[*int64]{Column: "owner_id"}
	docRole := &pgdb.Field[*string]{Column: "role"}
	docPermissions := &pgdb.Field[int32]{Column: "permissions", HasDef: true}
	app.SetItem(&pgdb.Model{
		Schema:             "documents",
		Table:              "documents",
		DefaultSearchField: "document_number",
		Fields: []pgdb.ModelField{
			docID,
			docCreated,
			docUpdated,
			docNumber,
			docName,
			docRevisionNumber,
			docIssued,
			docContent,
			docLuaScript,
			docTemplateID,
			docOwnerID,
			docRole,
			docPermissions,
		},
	}, "models", "documents", "document")

	tmplLinkTmplID := &pgdb.Field[int64]{Column: "template_id", Required: true}
	tmplLinkTagID := &pgdb.Field[int64]{Column: "tag_id", Required: true}
	tmplLinkModel := &pgdb.Model{
		Schema: "documents",
		Table:  "document_template_tag_links",
		Fields: []pgdb.ModelField{tmplLinkTmplID, tmplLinkTagID},
	}

	tmplID := &pgdb.Field[int64]{
		Column:   "id",
		Required: true,
		HasDef:   true,
		ConstraintList: []pgdb.Constraint{
			pgdb.ManyToMany{
				ConstraintName: "tags",
				Through:        tmplLinkModel,
				ThroughLocal:   tmplLinkTmplID,
				ThroughRemote:  tmplLinkTagID,
				Remote:         tagModel,
				RemoteField:    tagID,
			},
		},
	}
	tmplCreated := &pgdb.Field[*time.Time]{Column: "created_at"}
	tmplUpdated := &pgdb.Field[*time.Time]{Column: "updated_at"}
	tmplName := &pgdb.Field[string]{Column: "name", Required: true}
	tmplNumFormat := &pgdb.Field[*string]{Column: "document_number_format"}
	tmplHTML := &pgdb.Field[*string]{Column: "html_template"}
	tmplDefaultContent := &pgdb.Field[string]{Column: "default_content", HasDef: true}
	tmplDefaultLuaScript := &pgdb.Field[string]{Column: "default_lua_script", HasDef: true}
	tmplOwnerID := &pgdb.Field[*int64]{Column: "owner_id"}
	tmplRole := &pgdb.Field[*string]{Column: "role"}
	tmplPermissions := &pgdb.Field[int32]{Column: "permissions", HasDef: true}
	app.SetItem(&pgdb.Model{
		Schema:             "documents",
		Table:              "document_templates",
		DefaultSearchField: "name",
		Fields: []pgdb.ModelField{
			tmplID,
			tmplCreated,
			tmplUpdated,
			tmplName,
			tmplNumFormat,
			tmplHTML,
			tmplDefaultContent,
			tmplDefaultLuaScript,
			tmplOwnerID,
			tmplRole,
			tmplPermissions,
		},
	}, "models", "documents", "document_template")

	prefID := &pgdb.Field[int64]{Column: "id", Required: true, HasDef: true}
	prefCreated := &pgdb.Field[*time.Time]{Column: "created_at"}
	prefUpdated := &pgdb.Field[*time.Time]{Column: "updated_at"}
	prefDefaultTemplateID := &pgdb.Field[*int64]{Column: "default_template_id"}
	app.SetItem(&pgdb.Model{
		Schema:             "documents",
		Table:              "document_preferences",
		DefaultSearchField: "default_template_id",
		Fields: []pgdb.ModelField{
			prefID,
			prefCreated,
			prefUpdated,
			prefDefaultTemplateID,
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
