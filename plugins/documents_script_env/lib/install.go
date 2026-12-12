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

	regCtx("create_document", `create_document({ document_number?, revision_number?, issued_date?, content?, lua_script?, tag_ids? }) -> int  // new document id. document_number is auto-generated from preferences if omitted. issued_date is YYYY-MM-DD.`, func(_ scriptenv.Ctx) scriptenv.Binding {
		return scriptenv.Func(func(c scriptenv.Ctx, args ...any) (any, error) {
			var obj map[string]any
			if len(args) > 0 && args[0] != nil {
				var err error
				obj, err = requireObjectArg("create_document", args)
				if err != nil {
					return nil, err
				}
			}
			input, err := parseDocumentWrite(obj, false)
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

	regCtx("update_document", `update_document({ id, document_number, revision_number?, issued_date?, content?, lua_script?, tag_ids? }) -> int  // updated document id (full replace; tag_ids preserves existing tags if omitted). issued_date is YYYY-MM-DD.`, func(_ scriptenv.Ctx) scriptenv.Binding {
		return scriptenv.Func(func(c scriptenv.Ctx, args ...any) (any, error) {
			obj, err := requireObjectArg("update_document", args)
			if err != nil {
				return nil, err
			}
			id, ok := asInt64(obj["id"])
			if !ok || id <= 0 {
				return nil, errors.New("update_document requires a positive document id")
			}
			input, err := parseDocumentWrite(obj, true)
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

	regCtx("get_document", `get_document({ id }) -> { id, document_number, revision_number, issued_date, content, lua_script, tag_ids, created_at, updated_at }`, func(_ scriptenv.Ctx) scriptenv.Binding {
		return scriptenv.Func(func(c scriptenv.Ctx, args ...any) (any, error) {
			id, err := parseIDArg("get_document", "document", args)
			if err != nil {
				return nil, err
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

	regCtx("search_documents", `search_documents({ query?, limit? }) -> { results: [{ id, document_number, revision_number, issued_date, content, lua_script, tag_ids, created_at, updated_at }] }`, func(_ scriptenv.Ctx) scriptenv.Binding {
		return scriptenv.Func(func(c scriptenv.Ctx, args ...any) (any, error) {
			query, limit := parseSearchArgs(args)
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

	// Document tag bindings

	regCtx("create_document_tag", `create_document_tag({ name, color? }) -> int  // new tag id. color is a 6-digit hex string (e.g. #6366f1).`, func(_ scriptenv.Ctx) scriptenv.Binding {
		return scriptenv.Func(func(c scriptenv.Ctx, args ...any) (any, error) {
			obj, err := requireObjectArg("create_document_tag", args)
			if err != nil {
				return nil, err
			}
			name, _ := obj["name"].(string)
			color, _ := obj["color"].(string)
			fn, ok := c.App.GetItem[documents.CreateDocumentTagFunc]("documents", "services", "create_document_tag")
			if !ok || fn == nil {
				return nil, errors.New("documents.services.create_document_tag not available")
			}
			t, err := fn(c.Context, name, color)
			if err != nil {
				return nil, err
			}
			return t.ID, nil
		})
	})

	regCtx("update_document_tag", `update_document_tag({ id, name, color? }) -> int  // updated tag id. color is a 6-digit hex string (e.g. #6366f1).`, func(_ scriptenv.Ctx) scriptenv.Binding {
		return scriptenv.Func(func(c scriptenv.Ctx, args ...any) (any, error) {
			obj, err := requireObjectArg("update_document_tag", args)
			if err != nil {
				return nil, err
			}
			id, ok := asInt64(obj["id"])
			if !ok || id <= 0 {
				return nil, errors.New("update_document_tag requires a positive document tag id")
			}
			name, _ := obj["name"].(string)
			color, _ := obj["color"].(string)
			fn, ok := c.App.GetItem[documents.UpdateDocumentTagFunc]("documents", "services", "update_document_tag")
			if !ok || fn == nil {
				return nil, errors.New("documents.services.update_document_tag not available")
			}
			t, err := fn(c.Context, id, name, color)
			if err != nil {
				return nil, err
			}
			return t.ID, nil
		})
	})

	regCtx("get_document_tag", `get_document_tag({ id }) -> { id, name, color }`, func(_ scriptenv.Ctx) scriptenv.Binding {
		return scriptenv.Func(func(c scriptenv.Ctx, args ...any) (any, error) {
			id, err := parseIDArg("get_document_tag", "document tag", args)
			if err != nil {
				return nil, err
			}
			fn, ok := c.App.GetItem[documents.GetDocumentTagFunc]("documents", "services", "get_document_tag")
			if !ok || fn == nil {
				return nil, errors.New("documents.services.get_document_tag not available")
			}
			t, err := fn(c.Context, id)
			if err != nil {
				return nil, err
			}
			return documentTagMap(t), nil
		})
	})

	regCtx("search_document_tags", `search_document_tags({ query?, limit? }) -> { results: [{ id, name, color }] }`, func(_ scriptenv.Ctx) scriptenv.Binding {
		return scriptenv.Func(func(c scriptenv.Ctx, args ...any) (any, error) {
			query, limit := parseSearchArgs(args)
			fn, ok := c.App.GetItem[documents.SearchDocumentTagsFunc]("documents", "services", "search_document_tags")
			if !ok || fn == nil {
				return nil, errors.New("documents.services.search_document_tags not available")
			}
			rows, err := fn(c.Context, query, limit)
			if err != nil {
				return nil, err
			}
			results := make([]map[string]any, 0, len(rows))
			for _, t := range rows {
				results = append(results, documentTagMap(t))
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
			id, err := parseIDArg("delete_document", "document", args)
			if err != nil {
				return nil, err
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

	regHITL(llmassistant.HITLBinding{
		Name: "delete_document_tag",
		Doc:  "delete_document_tag({ id }) -> { deleted, id }  // requires human approval. Removes the tag from documents.",
		Run: func(ctx context.Context, app *core.App, _ *int64, args []any) (any, error) {
			id, err := parseIDArg("delete_document_tag", "document tag", args)
			if err != nil {
				return nil, err
			}
			delFn, ok := app.GetItem[documents.DeleteDocumentTagFunc]("documents", "services", "delete_document_tag")
			if !ok || delFn == nil {
				return nil, errors.New("documents.services.delete_document_tag not available")
			}
			if err := delFn(ctx, id); err != nil {
				return nil, err
			}
			return map[string]any{"deleted": true, "id": id}, nil
		},
	})
}

func parseDocumentWrite(obj map[string]any, isUpdate bool) (documents.DocumentWrite, error) {
	if obj == nil {
		return documents.DocumentWrite{ReplaceTags: !isUpdate}, nil
	}
	docNumber, _ := obj["document_number"].(string)
	revisionNumber, _ := obj["revision_number"].(string)
	content, _ := obj["content"].(string)
	luaScript, _ := obj["lua_script"].(string)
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
	tagIDs, hasTags := parseInt64Slice(obj["tag_ids"])
	return documents.DocumentWrite{
		DocumentNumber: strings.TrimSpace(docNumber),
		RevisionNumber: strings.TrimSpace(revisionNumber),
		IssuedDate:     issuedDate,
		Content:        content,
		LuaScript:      luaScript,
		TagIDs:         tagIDs,
		ReplaceTags:    !isUpdate || hasTags,
	}, nil
}

func documentMap(d documents.Document) map[string]any {
	var issuedDate any
	if d.IssuedDate != nil {
		issuedDate = d.IssuedDate.UTC().Format("2006-01-02")
	}
	var createdAt any
	if d.CreatedAt != nil {
		createdAt = d.CreatedAt.UTC().Format(time.RFC3339Nano)
	}
	var updatedAt any
	if d.UpdatedAt != nil {
		updatedAt = d.UpdatedAt.UTC().Format(time.RFC3339Nano)
	}
	tagIDs := d.TagIDs
	if tagIDs == nil {
		tagIDs = []int64{}
	}
	return map[string]any{
		"id":              d.ID,
		"document_number": d.DocumentNumber,
		"revision_number": d.RevisionNumber,
		"issued_date":     issuedDate,
		"content":         d.Content,
		"lua_script":      d.LuaScript,
		"tag_ids":         tagIDs,
		"created_at":      createdAt,
		"updated_at":      updatedAt,
	}
}

func documentTagMap(t documents.DocumentTag) map[string]any {
	return map[string]any{
		"id":    t.ID,
		"name":  t.Name,
		"color": documents.FormatTagColor(t.Color),
	}
}

func parseIDArg(name, noun string, args []any) (int64, error) {
	obj, err := requireObjectArg(name, args)
	if err != nil {
		return 0, err
	}
	id, ok := asInt64(obj["id"])
	if !ok || id <= 0 {
		return 0, fmt.Errorf("%s requires a positive %s id", name, noun)
	}
	return id, nil
}

func parseSearchArgs(args []any) (string, int) {
	var query string
	limit := 20
	if len(args) > 0 && args[0] != nil {
		if obj, ok := args[0].(map[string]any); ok {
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
	}
	return query, limit
}

func parseInt64Slice(v any) ([]int64, bool) {
	if v == nil {
		return nil, false
	}
	switch raw := v.(type) {
	case []any:
		out := make([]int64, 0, len(raw))
		for _, item := range raw {
			if n, ok := asInt64(item); ok && n > 0 {
				out = append(out, n)
			}
		}
		return out, true
	case map[string]any:
		if len(raw) == 0 {
			return []int64{}, true
		}
		return nil, false
	default:
		return nil, false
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
