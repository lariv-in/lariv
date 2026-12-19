package lib

import (
	"context"
	"strings"
	"time"

	"github.com/lariv-in/lariv/core"
)

// DocumentWrite holds the fields for creating or updating a Document.
type DocumentWrite struct {
	// DocumentNumber is auto-allocated via nextDocumentNumber when empty on create;
	// it is required on update.
	DocumentNumber string
	Name           string
	RevisionNumber string
	IssuedDate     *time.Time
	Content        string
	LuaScript      string
	TemplateID     *int64
	TagIDs         []int64
	// ReplaceTags controls whether UpdateDocumentFunc synchronizes TagIDs.
	ReplaceTags bool
}

// DocumentTemplateWrite holds the fields for creating or updating a DocumentTemplate.
type DocumentTemplateWrite struct {
	Name                 string
	DocumentNumberFormat string
	HTMLTemplate         string
	DefaultContent       string
	DefaultLuaScript     string
	TagIDs               []int64
	// ReplaceTags controls whether UpdateDocumentTemplateFunc synchronizes TagIDs.
	ReplaceTags bool
}

// Typed service functions published under documents.services.* by Install.
// Note: CreateDocumentFunc and CreateDocumentTemplateFunc assign Legacy() open access (no owner/role).
type (
	// CreateDocumentFunc is stored at documents.services.create_document.
	CreateDocumentFunc func(ctx context.Context, input DocumentWrite) (Document, error)
	// UpdateDocumentFunc is stored at documents.services.update_document.
	UpdateDocumentFunc func(ctx context.Context, id int64, input DocumentWrite) (Document, error)
	// GetDocumentFunc is stored at documents.services.get_document.
	GetDocumentFunc func(ctx context.Context, id int64) (Document, error)
	// SearchDocumentsFunc is stored at documents.services.search_documents (defaults limit <= 0 to 20).
	SearchDocumentsFunc func(ctx context.Context, query string, limit int) ([]Document, error)
	// DeleteDocumentFunc is stored at documents.services.delete_document.
	DeleteDocumentFunc func(ctx context.Context, id int64) error
	// CreateDocumentTagFunc is stored at documents.services.create_document_tag.
	CreateDocumentTagFunc func(ctx context.Context, name, color string) (DocumentTag, error)
	// UpdateDocumentTagFunc is stored at documents.services.update_document_tag.
	UpdateDocumentTagFunc func(ctx context.Context, id int64, name, color string) (DocumentTag, error)
	// GetDocumentTagFunc is stored at documents.services.get_document_tag.
	GetDocumentTagFunc func(ctx context.Context, id int64) (DocumentTag, error)
	// SearchDocumentTagsFunc is stored at documents.services.search_document_tags (defaults limit <= 0 to 20).
	SearchDocumentTagsFunc func(ctx context.Context, query string, limit int) ([]DocumentTag, error)
	// DeleteDocumentTagFunc is stored at documents.services.delete_document_tag.
	DeleteDocumentTagFunc func(ctx context.Context, id int64) error
	// ListDocumentRevisionsFunc is stored at documents.services.list_document_revisions.
	ListDocumentRevisionsFunc func(ctx context.Context, documentID int64, limit, offset int) ([]DocumentRevision, int64, error)
	// GetDocumentRevisionFunc is stored at documents.services.get_document_revision.
	GetDocumentRevisionFunc func(ctx context.Context, documentID, revisionID int64) (DocumentRevision, error)
	// RestoreDocumentRevisionFunc is stored at documents.services.restore_document_revision.
	RestoreDocumentRevisionFunc func(ctx context.Context, documentID, revisionID int64, actorID *int64) (Document, error)
	// PruneAutosaveRevisionsFunc is stored at documents.services.prune_autosave_revisions.
	PruneAutosaveRevisionsFunc func(ctx context.Context, documentID int64) (int64, error)
	// CreateDocumentTemplateFunc is stored at documents.services.create_document_template.
	CreateDocumentTemplateFunc func(ctx context.Context, input DocumentTemplateWrite) (DocumentTemplate, error)
	// UpdateDocumentTemplateFunc is stored at documents.services.update_document_template.
	UpdateDocumentTemplateFunc func(ctx context.Context, id int64, input DocumentTemplateWrite) (DocumentTemplate, error)
	// GetDocumentTemplateFunc is stored at documents.services.get_document_template.
	GetDocumentTemplateFunc func(ctx context.Context, id int64) (DocumentTemplate, error)
	// SearchDocumentTemplatesFunc is stored at documents.services.search_document_templates (defaults limit <= 0 to 20).
	SearchDocumentTemplatesFunc func(ctx context.Context, query string, limit int) ([]DocumentTemplate, error)
	// DeleteDocumentTemplateFunc is stored at documents.services.delete_document_template.
	DeleteDocumentTemplateFunc func(ctx context.Context, id int64) error
)

func installServices(app *core.App) {
	app.SetItem(CreateDocumentFunc(func(ctx context.Context, input DocumentWrite) (Document, error) {
		pool, err := poolFromBus(app)
		if err != nil {
			return Document{}, err
		}
		num := strings.TrimSpace(input.DocumentNumber)
		if num == "" {
			num, err = nextDocumentNumber(ctx, pool, input.TemplateID)
			if err != nil {
				return Document{}, err
			}
		}
		doc, err := createDocumentFull(ctx, pool, num, strings.TrimSpace(input.Name), strings.TrimSpace(input.RevisionNumber), input.IssuedDate, input.Content, input.LuaScript, input.TemplateID, nil, input.TagIDs)
		if err != nil {
			return Document{}, err
		}
		if err := setAccess(ctx, pool, kindDocument, doc.ID, newAccess(nil, "", 0)); err != nil {
			return Document{}, err
		}
		doc.TagIDs = normalizeTagIDs(input.TagIDs)
		return doc, nil
	}), "documents", "services", "create_document")

	app.SetItem(UpdateDocumentFunc(func(ctx context.Context, id int64, input DocumentWrite) (Document, error) {
		pool, err := poolFromBus(app)
		if err != nil {
			return Document{}, err
		}
		num := strings.TrimSpace(input.DocumentNumber)
		if num == "" {
			return Document{}, ValidationError{Message: "document_number is required"}
		}
		doc, err := updateDocumentFull(ctx, pool, id, num, strings.TrimSpace(input.Name), strings.TrimSpace(input.RevisionNumber), input.IssuedDate, input.Content, input.LuaScript, input.TemplateID, input.TemplateID != nil, input.TagIDs, input.ReplaceTags, RevisionSourceManual, nil, nil)
		if err != nil {
			return Document{}, err
		}
		tags, err := listTagsForDocument(ctx, pool, doc.ID)
		if err != nil {
			return Document{}, err
		}
		doc.TagIDs = tagIDsFromTags(tags)
		return doc, nil
	}), "documents", "services", "update_document")

	app.SetItem(GetDocumentFunc(func(ctx context.Context, id int64) (Document, error) {
		pool, err := poolFromBus(app)
		if err != nil {
			return Document{}, err
		}
		doc, err := getDocument(ctx, pool, id)
		if err != nil {
			return Document{}, err
		}
		tags, err := listTagsForDocument(ctx, pool, doc.ID)
		if err != nil {
			return Document{}, err
		}
		doc.TagIDs = tagIDsFromTags(tags)
		return doc, nil
	}), "documents", "services", "get_document")

	app.SetItem(SearchDocumentsFunc(func(ctx context.Context, query string, limit int) ([]Document, error) {
		pool, err := poolFromBus(app)
		if err != nil {
			return nil, err
		}
		model, err := documentModel(app)
		if err != nil {
			return nil, err
		}
		if limit <= 0 {
			limit = 20
		}
		rows, _, err := listDocuments(ctx, pool, model, query, "", 1, limit, nil, nil)
		if err != nil || len(rows) == 0 {
			return rows, err
		}
		docIDs := make([]int64, len(rows))
		for i := range rows {
			docIDs[i] = rows[i].ID
		}
		byDoc, err := listTagsForDocuments(ctx, pool, docIDs)
		if err != nil {
			return nil, err
		}
		for i := range rows {
			rows[i].TagIDs = tagIDsFromTags(byDoc[rows[i].ID])
		}
		return rows, nil
	}), "documents", "services", "search_documents")

	app.SetItem(DeleteDocumentFunc(func(ctx context.Context, id int64) error {
		pool, err := poolFromBus(app)
		if err != nil {
			return err
		}
		return deleteDocument(ctx, pool, id)
	}), "documents", "services", "delete_document")

	app.SetItem(CreateDocumentTagFunc(func(ctx context.Context, name, color string) (DocumentTag, error) {
		pool, err := poolFromBus(app)
		if err != nil {
			return DocumentTag{}, err
		}
		trimmedName, parsedColor, err := parseTagInput(name, color)
		if err != nil {
			return DocumentTag{}, err
		}
		return insertDocumentTag(ctx, pool, trimmedName, parsedColor)
	}), "documents", "services", "create_document_tag")

	app.SetItem(UpdateDocumentTagFunc(func(ctx context.Context, id int64, name, color string) (DocumentTag, error) {
		pool, err := poolFromBus(app)
		if err != nil {
			return DocumentTag{}, err
		}
		trimmedName, parsedColor, err := parseTagInput(name, color)
		if err != nil {
			return DocumentTag{}, err
		}
		return updateDocumentTag(ctx, pool, id, trimmedName, parsedColor)
	}), "documents", "services", "update_document_tag")

	app.SetItem(GetDocumentTagFunc(func(ctx context.Context, id int64) (DocumentTag, error) {
		pool, err := poolFromBus(app)
		if err != nil {
			return DocumentTag{}, err
		}
		return findDocumentTag(ctx, pool, id)
	}), "documents", "services", "get_document_tag")

	app.SetItem(SearchDocumentTagsFunc(func(ctx context.Context, query string, limit int) ([]DocumentTag, error) {
		pool, err := poolFromBus(app)
		if err != nil {
			return nil, err
		}
		model, _ := documentTagModel(app)
		if limit <= 0 {
			limit = 20
		}
		rows, _, err := listDocumentTags(ctx, pool, model, query, "", 1, limit)
		return rows, err
	}), "documents", "services", "search_document_tags")

	app.SetItem(DeleteDocumentTagFunc(func(ctx context.Context, id int64) error {
		pool, err := poolFromBus(app)
		if err != nil {
			return err
		}
		return deleteDocumentTag(ctx, pool, id)
	}), "documents", "services", "delete_document_tag")

	app.SetItem(ListDocumentRevisionsFunc(func(ctx context.Context, documentID int64, limit, offset int) ([]DocumentRevision, int64, error) {
		pool, err := poolFromBus(app)
		if err != nil {
			return nil, 0, err
		}
		return listDocumentRevisions(ctx, pool, documentID, limit, offset)
	}), "documents", "services", "list_document_revisions")

	app.SetItem(GetDocumentRevisionFunc(func(ctx context.Context, documentID, revisionID int64) (DocumentRevision, error) {
		pool, err := poolFromBus(app)
		if err != nil {
			return DocumentRevision{}, err
		}
		return getDocumentRevision(ctx, pool, documentID, revisionID)
	}), "documents", "services", "get_document_revision")

	app.SetItem(RestoreDocumentRevisionFunc(func(ctx context.Context, documentID, revisionID int64, actorID *int64) (Document, error) {
		pool, err := poolFromBus(app)
		if err != nil {
			return Document{}, err
		}
		return restoreDocumentRevision(ctx, pool, documentID, revisionID, actorID)
	}), "documents", "services", "restore_document_revision")

	app.SetItem(PruneAutosaveRevisionsFunc(func(ctx context.Context, documentID int64) (int64, error) {
		pool, err := poolFromBus(app)
		if err != nil {
			return 0, err
		}
		return pruneAutosaveRevisions(ctx, pool, documentID)
	}), "documents", "services", "prune_autosave_revisions")

	app.SetItem(CreateDocumentTemplateFunc(func(ctx context.Context, input DocumentTemplateWrite) (DocumentTemplate, error) {
		pool, err := poolFromBus(app)
		if err != nil {
			return DocumentTemplate{}, err
		}
		tmpl, err := insertDocumentTemplate(ctx, pool, input.Name, input.DocumentNumberFormat, input.HTMLTemplate, input.DefaultContent, input.DefaultLuaScript, input.TagIDs)
		if err != nil {
			return DocumentTemplate{}, err
		}
		if err := setAccess(ctx, pool, kindTemplate, tmpl.ID, newAccess(nil, "", 0)); err != nil {
			return DocumentTemplate{}, err
		}
		return tmpl, nil
	}), "documents", "services", "create_document_template")

	app.SetItem(UpdateDocumentTemplateFunc(func(ctx context.Context, id int64, input DocumentTemplateWrite) (DocumentTemplate, error) {
		pool, err := poolFromBus(app)
		if err != nil {
			return DocumentTemplate{}, err
		}
		return updateDocumentTemplate(ctx, pool, id, input.Name, input.DocumentNumberFormat, input.HTMLTemplate, input.DefaultContent, input.DefaultLuaScript, input.TagIDs, input.ReplaceTags)
	}), "documents", "services", "update_document_template")

	app.SetItem(GetDocumentTemplateFunc(func(ctx context.Context, id int64) (DocumentTemplate, error) {
		pool, err := poolFromBus(app)
		if err != nil {
			return DocumentTemplate{}, err
		}
		return findDocumentTemplate(ctx, pool, id)
	}), "documents", "services", "get_document_template")

	app.SetItem(SearchDocumentTemplatesFunc(func(ctx context.Context, query string, limit int) ([]DocumentTemplate, error) {
		pool, err := poolFromBus(app)
		if err != nil {
			return nil, err
		}
		model, err := documentTemplateModel(app)
		if err != nil {
			return nil, err
		}
		if limit <= 0 {
			limit = 20
		}
		rows, _, err := listDocumentTemplates(ctx, pool, model, query, "", 1, limit, nil)
		return rows, err
	}), "documents", "services", "search_document_templates")

	app.SetItem(DeleteDocumentTemplateFunc(func(ctx context.Context, id int64) error {
		pool, err := poolFromBus(app)
		if err != nil {
			return err
		}
		return deleteDocumentTemplate(ctx, pool, id)
	}), "documents", "services", "delete_document_template")
}

func tagIDsFromTags(tags []DocumentTag) []int64 {
	if len(tags) == 0 {
		return nil
	}
	ids := make([]int64, len(tags))
	for i, t := range tags {
		ids[i] = t.ID
	}
	return ids
}

func parseTagInput(name, color string) (string, int32, error) {
	trimmedName := strings.TrimSpace(name)
	if trimmedName == "" {
		return "", 0, ValidationError{Message: "Tag name is required."}
	}
	trimmedColor := strings.TrimSpace(color)
	if trimmedColor == "" {
		return trimmedName, defaultTagColor, nil
	}
	u24, ok := hexToU24(trimmedColor)
	if !ok {
		return "", 0, ValidationError{Message: "Color must be a 6-digit hex code (e.g. #6366f1)."}
	}
	return trimmedName, int32(u24), nil
}
