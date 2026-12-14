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

// Install registers document, tag, and template CRUD bindings in script_env
// and HITL-gated delete bindings in llm_assistant.
func Install(app *core.App) error {
	if app == nil {
		return errors.New("app is nil")
	}
	installScriptBindings(app)
	installHITLBindings(app)
	return nil
}

const luaScriptDoc = `lua_script runs in a sandboxed Lua environment to handle template logic before rendering content with Go text/template. Base modules/globals: string (without string.dump), table, math, _G, _VERSION, assert, error, ipairs, next, pairs, pcall, select, tonumber, tostring, type, unpack, xpcall (no os, io, or load). When documents_filesystem is enabled, read-only permission-checked fs (fs.read, fs.list, fs.stat, fs.exists), require(module) for filesystem .lua files, and {{ template "/path/or/id" . }} VNode resolution in Markdown/HTML templates are also available. When non-empty, lua_script must return a Lua table (empty -> {}); the returned table is converted to Go maps/slices/primitives and passed as the root data context (.) to the Markdown text/template in content (e.g. return { title = "Hi", items = { "a", "b" } } -> {{.title}}, {{range .items}}{{.}}{{end}}).`

func installScriptBindings(app *core.App) {
	regCtx, ok := app.GetItem[scriptenv.RegisterContextualFunc]("script_env", "services", "register_contextual")
	if !ok || regCtx == nil {
		return
	}

	regCtx("create_document", `create_document({ document_number?, name?, revision_number?, issued_date?, content?, lua_script?, template_id?, tag_ids? }) -> int  // new document id. document_number is auto-generated from template/preferences if omitted. issued_date is YYYY-MM-DD. `+luaScriptDoc, func(_ scriptenv.Ctx) scriptenv.Binding {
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

	regCtx("update_document", `update_document({ id, document_number, name?, revision_number?, issued_date?, content?, lua_script?, template_id?, tag_ids? }) -> int  // updated document id (full replace; template_id and tag_ids preserve existing values if omitted). issued_date is YYYY-MM-DD. `+luaScriptDoc, func(_ scriptenv.Ctx) scriptenv.Binding {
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

	regCtx("get_document", `get_document({ id }) -> { id, document_number, name, revision_number, issued_date, content, lua_script, template_id, tag_ids, created_at, updated_at }`, func(_ scriptenv.Ctx) scriptenv.Binding {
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

	regCtx("get_document_html", `get_document_html({ id }) -> string  // rendered HTML of the document using its template (or default template).`, func(_ scriptenv.Ctx) scriptenv.Binding {
		return scriptenv.Func(func(c scriptenv.Ctx, args ...any) (any, error) {
			id, err := parseIDArg("get_document_html", "document", args)
			if err != nil {
				return nil, err
			}
			getFn, ok := c.App.GetItem[documents.GetDocumentFunc]("documents", "services", "get_document")
			if !ok || getFn == nil {
				return nil, errors.New("documents.services.get_document not available")
			}
			doc, err := getFn(c.Context, id)
			if err != nil {
				return nil, err
			}
			var tmplVal string
			if doc.TemplateID != nil && *doc.TemplateID > 0 {
				getTmplFn, ok := c.App.GetItem[documents.GetDocumentTemplateFunc]("documents", "services", "get_document_template")
				if !ok || getTmplFn == nil {
					return nil, errors.New("documents.services.get_document_template not available")
				}
				tmpl, err := getTmplFn(c.Context, *doc.TemplateID)
				if err != nil && !errors.As(err, &documents.NotFoundError{}) {
					return nil, err
				}
				if err == nil {
					tmplVal = tmpl.HTMLTemplate
				}
			}
			return documents.RenderDocumentHTML(c.Context, c.App, doc, tmplVal)
		})
	})

	regCtx("search_documents", `search_documents({ query?, limit? }) -> { results: [{ id, document_number, name, revision_number, issued_date, content, lua_script, template_id, tag_ids, created_at, updated_at }] }`, func(_ scriptenv.Ctx) scriptenv.Binding {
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

	// Document template bindings

	regCtx("create_document_template", `create_document_template({ name, document_number_format?, html_template?, tag_ids? }) -> int  // new document template id.`, func(_ scriptenv.Ctx) scriptenv.Binding {
		return scriptenv.Func(func(c scriptenv.Ctx, args ...any) (any, error) {
			obj, err := requireObjectArg("create_document_template", args)
			if err != nil {
				return nil, err
			}
			input := parseDocumentTemplateWrite(obj, false)
			if input.Name == "" {
				return nil, errors.New("name is required")
			}
			fn, ok := c.App.GetItem[documents.CreateDocumentTemplateFunc]("documents", "services", "create_document_template")
			if !ok || fn == nil {
				return nil, errors.New("documents.services.create_document_template not available")
			}
			tmpl, err := fn(c.Context, input)
			if err != nil {
				return nil, err
			}
			return tmpl.ID, nil
		})
	})

	regCtx("update_document_template", `update_document_template({ id, name, document_number_format?, html_template?, tag_ids? }) -> int  // updated document template id (full replace; tag_ids preserves existing tags if omitted).`, func(_ scriptenv.Ctx) scriptenv.Binding {
		return scriptenv.Func(func(c scriptenv.Ctx, args ...any) (any, error) {
			obj, err := requireObjectArg("update_document_template", args)
			if err != nil {
				return nil, err
			}
			id, ok := asInt64(obj["id"])
			if !ok || id <= 0 {
				return nil, errors.New("update_document_template requires a positive document template id")
			}
			input := parseDocumentTemplateWrite(obj, true)
			if input.Name == "" {
				return nil, errors.New("name is required")
			}
			fn, ok := c.App.GetItem[documents.UpdateDocumentTemplateFunc]("documents", "services", "update_document_template")
			if !ok || fn == nil {
				return nil, errors.New("documents.services.update_document_template not available")
			}
			tmpl, err := fn(c.Context, id, input)
			if err != nil {
				return nil, err
			}
			return tmpl.ID, nil
		})
	})

	regCtx("get_document_template", `get_document_template({ id }) -> { id, name, document_number_format, html_template, tag_ids, created_at, updated_at }`, func(_ scriptenv.Ctx) scriptenv.Binding {
		return scriptenv.Func(func(c scriptenv.Ctx, args ...any) (any, error) {
			id, err := parseIDArg("get_document_template", "document template", args)
			if err != nil {
				return nil, err
			}
			fn, ok := c.App.GetItem[documents.GetDocumentTemplateFunc]("documents", "services", "get_document_template")
			if !ok || fn == nil {
				return nil, errors.New("documents.services.get_document_template not available")
			}
			tmpl, err := fn(c.Context, id)
			if err != nil {
				return nil, err
			}
			return documentTemplateMap(tmpl), nil
		})
	})

	regCtx("search_document_templates", `search_document_templates({ query?, limit? }) -> { results: [{ id, name, document_number_format, html_template, tag_ids, created_at, updated_at }] }`, func(_ scriptenv.Ctx) scriptenv.Binding {
		return scriptenv.Func(func(c scriptenv.Ctx, args ...any) (any, error) {
			query, limit := parseSearchArgs(args)
			fn, ok := c.App.GetItem[documents.SearchDocumentTemplatesFunc]("documents", "services", "search_document_templates")
			if !ok || fn == nil {
				return nil, errors.New("documents.services.search_document_templates not available")
			}
			rows, err := fn(c.Context, query, limit)
			if err != nil {
				return nil, err
			}
			results := make([]map[string]any, 0, len(rows))
			for _, tmpl := range rows {
				results = append(results, documentTemplateMap(tmpl))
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

	regHITL(llmassistant.HITLBinding{
		Name: "delete_document_template",
		Doc:  "delete_document_template({ id }) -> { deleted, id }  // requires human approval",
		Run: func(ctx context.Context, app *core.App, _ *int64, args []any) (any, error) {
			id, err := parseIDArg("delete_document_template", "document template", args)
			if err != nil {
				return nil, err
			}
			delFn, ok := app.GetItem[documents.DeleteDocumentTemplateFunc]("documents", "services", "delete_document_template")
			if !ok || delFn == nil {
				return nil, errors.New("documents.services.delete_document_template not available")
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
	name, _ := obj["name"].(string)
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
	var templateID *int64
	if raw, exists := obj["template_id"]; exists && raw != nil {
		id, ok := asInt64(raw)
		if !ok || id <= 0 {
			return documents.DocumentWrite{}, errors.New("template_id must be a positive integer")
		}
		templateID = &id
	}
	tagIDs, hasTags := parseInt64Slice(obj["tag_ids"])
	return documents.DocumentWrite{
		DocumentNumber: strings.TrimSpace(docNumber),
		Name:           strings.TrimSpace(name),
		RevisionNumber: strings.TrimSpace(revisionNumber),
		IssuedDate:     issuedDate,
		Content:        content,
		LuaScript:      luaScript,
		TemplateID:     templateID,
		TagIDs:         tagIDs,
		ReplaceTags:    !isUpdate || hasTags,
	}, nil
}

func parseDocumentTemplateWrite(obj map[string]any, isUpdate bool) documents.DocumentTemplateWrite {
	name, _ := obj["name"].(string)
	docNumFormat, _ := obj["document_number_format"].(string)
	htmlTmpl, _ := obj["html_template"].(string)
	tagIDs, hasTags := parseInt64Slice(obj["tag_ids"])
	return documents.DocumentTemplateWrite{
		Name:                 strings.TrimSpace(name),
		DocumentNumberFormat: strings.TrimSpace(docNumFormat),
		HTMLTemplate:         htmlTmpl,
		TagIDs:               tagIDs,
		ReplaceTags:          !isUpdate || hasTags,
	}
}

func documentMap(d documents.Document) map[string]any {
	var issuedDate any
	if d.IssuedDate != nil {
		issuedDate = d.IssuedDate.UTC().Format("2006-01-02")
	}
	var templateID any
	if d.TemplateID != nil {
		templateID = *d.TemplateID
	}
	createdAt := formatOptionalTime(d.CreatedAt)
	updatedAt := formatOptionalTime(d.UpdatedAt)
	tagIDs := d.TagIDs
	if tagIDs == nil {
		tagIDs = []int64{}
	}
	return map[string]any{
		"id":              d.ID,
		"document_number": d.DocumentNumber,
		"name":            d.Name,
		"revision_number": d.RevisionNumber,
		"issued_date":     issuedDate,
		"content":         d.Content,
		"lua_script":      d.LuaScript,
		"template_id":     templateID,
		"tag_ids":         tagIDs,
		"created_at":      createdAt,
		"updated_at":      updatedAt,
	}
}

func documentTemplateMap(t documents.DocumentTemplate) map[string]any {
	tagIDs := t.TagIDs
	if tagIDs == nil {
		tagIDs = []int64{}
	}
	return map[string]any{
		"id":                     t.ID,
		"name":                   t.Name,
		"document_number_format": t.DocumentNumberFormat,
		"html_template":          t.HTMLTemplate,
		"tag_ids":                tagIDs,
		"created_at":             formatOptionalTime(t.CreatedAt),
		"updated_at":             formatOptionalTime(t.UpdatedAt),
	}
}

func formatOptionalTime(t *time.Time) any {
	if t == nil {
		return nil
	}
	return t.UTC().Format(time.RFC3339Nano)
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
