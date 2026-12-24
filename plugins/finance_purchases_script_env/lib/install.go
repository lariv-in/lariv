package lib

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/a-h/templ"
	"github.com/lariv-in/lariv/core"
	financepurchases "github.com/lariv-in/lariv/plugins/finance_purchases/lib"
	scriptenv "github.com/lariv-in/lariv/plugins/script_env/lib"
)

// Install registers the contextual, read-only search_purchases Lua binding in
// script_env and the HITL-gated delete_draft_purchase binding in script_env.
// Missing registrar services are silently skipped; a nil app returns an error.
func Install(app *core.App) error {
	if app == nil {
		return errors.New("app is nil")
	}
	if regCtx, ok := app.GetItem[scriptenv.RegisterContextualFunc]("script_env", "services", "register_contextual"); ok && regCtx != nil {
		regCtx("search_purchases", `search_purchases({ tab?, query?, limit? }) -> { results: [{ id, kind, internal_number, number, total }] }`, func(_ scriptenv.Ctx) scriptenv.Binding {
			return scriptenv.Func(func(c scriptenv.Ctx, args ...any) (any, error) {
				var tab, q string
				limit := 20
				if len(args) > 0 && args[0] != nil {
					if obj, ok := args[0].(map[string]any); ok {
						tab, _ = obj["tab"].(string)
						q, _ = obj["query"].(string)
						if l, ok := asInt64(obj["limit"]); ok && l > 0 {
							limit = int(l)
						}
					}
				}
				fn, ok := c.App.GetItem[financepurchases.SearchPurchasesFunc]("finance_purchases", "services", "search_purchases")
				if !ok || fn == nil {
					return nil, errors.New("finance_purchases.services.search_purchases not available")
				}
				rows, err := fn(c.Context, tab, q, limit)
				if err != nil {
					return nil, err
				}
				results := make([]map[string]any, 0, len(rows))
				for _, r := range rows {
					results = append(results, map[string]any{
						"id":              r.ID,
						"kind":            r.Kind,
						"internal_number": r.InternalNumber,
						"number":          r.Number,
						"total":           r.Total.String(),
					})
				}
				return map[string]any{"results": results}, nil
			})
		})
	}
	if regHITL, ok := app.GetItem[scriptenv.RegisterHITLFunc]("script_env", "services", "register_hitl"); ok && regHITL != nil {
		if err := regHITL(scriptenv.HITLBinding{
			Name: "delete_draft_purchase",
			Doc:  "delete_draft_purchase({ id }) -> { deleted, id } // requires human approval",
			Format: func(_ context.Context, _ *core.App, args []any) (templ.Component, error) {
				if len(args) == 0 {
					return nil, errors.New("delete_draft_purchase requires { id }")
				}
				obj, ok := args[0].(map[string]any)
				if !ok {
					return nil, errors.New("delete_draft_purchase requires an object argument")
				}
				id, ok := asInt64(obj["id"])
				if !ok || id <= 0 {
					return nil, errors.New("delete_draft_purchase requires a positive id")
				}
				content := fmt.Sprintf(`<div style="font-size:0.75rem;"><div style="font-weight:600;color:var(--lariv-error,#ef4444);">Delete draft purchase #%d</div><div><span style="opacity:0.7;">Draft purchase ID: </span><span>#%d</span></div></div>`, id, id)
				return templ.ComponentFunc(func(_ context.Context, w io.Writer) error {
					_, err := io.WriteString(w, content)
					return err
				}), nil
			},
			Run: func(ctx context.Context, a *core.App, _ *int64, args []any) (any, error) {
				if len(args) == 0 {
					return nil, errors.New("delete_draft_purchase requires { id }")
				}
				obj, ok := args[0].(map[string]any)
				if !ok {
					return nil, errors.New("delete_draft_purchase requires an object argument")
				}
				id, ok := asInt64(obj["id"])
				if !ok || id <= 0 {
					return nil, errors.New("delete_draft_purchase requires a positive id")
				}
				fn, ok := a.GetItem[financepurchases.DeleteDraftPurchaseFunc]("finance_purchases", "services", "delete_draft")
				if !ok || fn == nil {
					return nil, errors.New("finance_purchases.services.delete_draft not available")
				}
				if err := fn(ctx, id); err != nil {
					return nil, err
				}
				return map[string]any{"deleted": true, "id": id}, nil
			},
		}); err != nil {
			return err
		}
	}
	return nil
}

// asInt64 converts int64, int, or float64 (truncating any fractional part) to int64.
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
