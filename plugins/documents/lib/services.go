package lib

import (
	"context"
	"strings"
	"time"

	"github.com/lariv-in/lariv/core"
)

// DocumentWrite holds the fields for creating or updating a Document.
type DocumentWrite struct {
	DocumentNumber string
	IssuedDate     *time.Time
	Content        string
	LuaScript      string
}

type (
	CreateDocumentFunc          func(ctx context.Context, input DocumentWrite) (Document, error)
	UpdateDocumentFunc          func(ctx context.Context, id int64, input DocumentWrite) (Document, error)
	GetDocumentFunc             func(ctx context.Context, id int64) (Document, error)
	SearchDocumentsFunc         func(ctx context.Context, query string, limit int) ([]Document, error)
	DeleteDocumentFunc          func(ctx context.Context, id int64) error
	ListDocumentRevisionsFunc   func(ctx context.Context, documentID int64, limit, offset int) ([]DocumentRevision, int64, error)
	GetDocumentRevisionFunc     func(ctx context.Context, documentID, revisionID int64) (DocumentRevision, error)
	RestoreDocumentRevisionFunc func(ctx context.Context, documentID, revisionID int64, actorID *int64) (Document, error)
	PruneAutosaveRevisionsFunc  func(ctx context.Context, documentID int64) (int64, error)
)

func installServices(app *core.App) {
	app.SetItem(CreateDocumentFunc(func(ctx context.Context, input DocumentWrite) (Document, error) {
		pool, err := poolFromBus(app)
		if err != nil {
			return Document{}, err
		}
		num := strings.TrimSpace(input.DocumentNumber)
		if num == "" {
			num, err = nextDocumentNumber(ctx, pool)
			if err != nil {
				return Document{}, err
			}
		}
		return createDocument(ctx, pool, num, input.IssuedDate, input.Content, input.LuaScript)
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
		if err := updateDocument(ctx, pool, id, num, input.IssuedDate, input.Content, input.LuaScript); err != nil {
			return Document{}, err
		}
		return getDocument(ctx, pool, id)
	}), "documents", "services", "update_document")

	app.SetItem(GetDocumentFunc(func(ctx context.Context, id int64) (Document, error) {
		pool, err := poolFromBus(app)
		if err != nil {
			return Document{}, err
		}
		return getDocument(ctx, pool, id)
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
		rows, _, err := listDocuments(ctx, pool, model, query, "", 1, limit, nil)
		return rows, err
	}), "documents", "services", "search_documents")

	app.SetItem(DeleteDocumentFunc(func(ctx context.Context, id int64) error {
		pool, err := poolFromBus(app)
		if err != nil {
			return err
		}
		return deleteDocument(ctx, pool, id)
	}), "documents", "services", "delete_document")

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
}
