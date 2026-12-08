package lib

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/lariv-in/lariv/core"
	documents "github.com/lariv-in/lariv/plugins/documents/lib"
	llmassistant "github.com/lariv-in/lariv/plugins/llm_assistant/lib"
	scriptenv "github.com/lariv-in/lariv/plugins/script_env/lib"
)

// Install registers document CRUD bindings in script_env and the HITL-gated
// delete_document binding in llm_assistant.
func Install(app *core.App) error {
	if app == nil {
		return errors.New("app is nil")
	}
	installScriptBindings(app)
	installHITLBindings(app)
	return nil
}

func installScriptBindings(app *core.App) {
	regCtx, ok := app.GetItem[scriptenv.RegisterContextualFunc]("script_env", "services", "register_contextual")
	if !ok || regCtx == nil {
		return
	}

	regCtx("create_document", `create_document({ document_number?, issued_date?, content? }) -> int  // new document id. document_number is auto-generated from preferences if omitted. issued_date is YYYY-MM-DD.`, func(_ scriptenv.Ctx) scriptenv.Binding {
		return scriptenv.Func(func(c scriptenv.Ctx, args ...any) (any, error) {
			var obj map[string]any
			if len(args) > 0 && args[0] != nil {
				var err error
				obj, err = requireObjectArg("create_document", args)
				if err != nil {
					return nil, err
				}
			}
			input, err := parseDocumentWrite(obj)
			if err != nil {
				return nil, err
			}
			createFn, ok := c.App.GetItem[documents.CreateDocumentFunc]("documents", "services", "create_document")
			if !ok || createFn == nil {
				return nil, errors.New("documents.services.create_document not available")
			}
			saved, err := createFn(c.Context, input)
			if err != nil {
				return nil, err
			}
			return saved.ID, nil
		})
	})

	regCtx("update_document", `update_document({ id, document_number, issued_date?, content? }) -> int  // updated document id (full replace). issued_date is YYYY-MM-DD.`, func(_ scriptenv.Ctx) scriptenv.Binding {
		return scriptenv.Func(func(c scriptenv.Ctx, args ...any) (any, error) {
			obj, err := requireObjectArg("update_document", args)
			if err != nil {
				return nil, err
			}
			id, ok := asInt64(obj["id"])
			if !ok || id <= 0 {
				return nil, errors.New("update_document requires a positive document id")
			}
			input, err := parseDocumentWrite(obj)
			if err != nil {
				return nil, err
			}
			if input.DocumentNumber == "" {
				return nil, errors.New("document_number is required")
			}
			updateFn, ok := c.App.GetItem[documents.UpdateDocumentFunc]("documents", "services", "update_document")
			if !ok || updateFn == nil {
				return nil, errors.New("documents.services.update_document not available")
			}
			saved, err := updateFn(c.Context, id, input)
			if err != nil {
				return nil, err
			}
			return saved.ID, nil
		})
	})

	regCtx("get_document", `get_document({ id }) -> { id, document_number, issued_date, content }`, func(_ scriptenv.Ctx) scriptenv.Binding {
		return scriptenv.Func(func(c scriptenv.Ctx, args ...any) (any, error) {
			obj, err := requireObjectArg("get_document", args)
			if err != nil {
				return nil, err
			}
			id, ok := asInt64(obj["id"])
			if !ok || id <= 0 {
				return nil, errors.New("get_document requires a positive document id")
			}
			getFn, ok := c.App.GetItem[documents.GetDocumentFunc]("documents", "services", "get_document")
			if !ok || getFn == nil {
				return nil, errors.New("documents.services.get_document not available")
			}
			row, err := getFn(c.Context, id)
			if err != nil {
				return nil, err
			}
			return documentMap(row), nil
		})
	})

	regCtx("search_documents", `search_documents({ query?, limit? }) -> { results: [{ id, document_number, issued_date, content }] }`, func(_ scriptenv.Ctx) scriptenv.Binding {
		return scriptenv.Func(func(c scriptenv.Ctx, args ...any) (any, error) {
			var query string
			limit := 20
			if len(args) > 0 && args[0] != nil {
				obj, err := requireObjectArg("search_documents", args)
				if err != nil {
					return nil, err
				}
				query, _ = obj["query"].(string)
				if v, exists := obj["limit"]; exists && v != nil {
					if l, ok := asInt64(v); ok && l > 0 {
						if l > 50 {
							l = 50
						}
						limit = int(l)
					}
				}
			}
			searchFn, ok := c.App.GetItem[documents.SearchDocumentsFunc]("documents", "services", "search_documents")
			if !ok || searchFn == nil {
				return nil, errors.New("documents.services.search_documents not available")
			}
			rows, err := searchFn(c.Context, query, limit)
			if err != nil {
				return nil, err
			}
			results := make([]map[string]any, 0, len(rows))
			for _, r := range rows {
				results = append(results, documentMap(r))
			}
			return map[string]any{"results": results}, nil
		})
	})
}

func installHITLBindings(app *core.App) {
	regHITL, ok := app.GetItem[llmassistant.RegisterHITLFunc]("llm_assistant", "services", "register_hitl")
	if !ok || regHITL == nil {
		return
	}
	regHITL(llmassistant.HITLBinding{
		Name: "delete_document",
		Doc:  "delete_document({ id }) -> { deleted, id }  // requires human approval",
		Run: func(ctx context.Context, app *core.App, _ *int64, args []any) (any, error) {
			obj, err := requireObjectArg("delete_document", args)
			if err != nil {
				return nil, err
			}
			id, ok := asInt64(obj["id"])
			if !ok || id <= 0 {
				return nil, errors.New("delete_document requires a positive document id")
			}
			delFn, ok := app.GetItem[documents.DeleteDocumentFunc]("documents", "services", "delete_document")
			if !ok || delFn == nil {
				return nil, errors.New("documents.services.delete_document not available")
			}
			if err := delFn(ctx, id); err != nil {
				return nil, err
			}
			return map[string]any{"deleted": true, "id": id}, nil
		},
	})
}

func parseDocumentWrite(obj map[string]any) (documents.DocumentWrite, error) {
	if obj == nil {
		return documents.DocumentWrite{}, nil
	}
	docNumber, _ := obj["document_number"].(string)
	content, _ := obj["content"].(string)
	var issuedDate *time.Time
	if raw, exists := obj["issued_date"]; exists && raw != nil {
		s, ok := raw.(string)
		if !ok {
			return documents.DocumentWrite{}, errors.New("issued_date must be a YYYY-MM-DD string")
		}
		trimmed := strings.TrimSpace(s)
		if trimmed != "" {
			parsed, err := time.Parse("2006-01-02", trimmed)
			if err != nil {
				return documents.DocumentWrite{}, errors.New("issued_date must be in YYYY-MM-DD format")
			}
			utc := parsed.UTC()
			issuedDate = &utc
		}
	}
	return documents.DocumentWrite{
		DocumentNumber: strings.TrimSpace(docNumber),
		IssuedDate:     issuedDate,
		Content:        content,
	}, nil
}

func documentMap(d documents.Document) map[string]any {
	var issuedDate any
	if d.IssuedDate != nil {
		issuedDate = d.IssuedDate.UTC().Format("2006-01-02")
	}
	return map[string]any{
		"id":              d.ID,
		"document_number": d.DocumentNumber,
		"issued_date":     issuedDate,
		"content":         d.Content,
	}
}

func requireObjectArg(name string, args []any) (map[string]any, error) {
	if len(args) < 1 || args[0] == nil {
		return nil, fmt.Errorf("%s requires an object argument", name)
	}
	m, ok := args[0].(map[string]any)
	if !ok {
		return nil, fmt.Errorf("%s requires an object argument", name)
	}
	return m, nil
}

func asInt64(v any) (int64, bool) {
	switch n := v.(type) {
	case int64:
		return n, true
	case int:
		return int64(n), true
	case float64:
		return int64(n), true
	default:
		return 0, false
	}
}
