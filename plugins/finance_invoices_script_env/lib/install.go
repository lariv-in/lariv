package lib

import (
	"context"
	"errors"

	"github.com/lariv-in/lariv/core"
	financeinvoices "github.com/lariv-in/lariv/plugins/finance_invoices/lib"
	llmassistant "github.com/lariv-in/lariv/plugins/llm_assistant/lib"
	scriptenv "github.com/lariv-in/lariv/plugins/script_env/lib"
)

func Install(app *core.App) error {
	if app == nil {
		return errors.New("app is nil")
	}
	if regCtx, ok := app.GetItem[scriptenv.RegisterContextualFunc]("script_env", "services", "register_contextual"); ok && regCtx != nil {
		regCtx("search_invoices", `search_invoices({ tab?, query?, limit? }) -> { results: [{ id, kind, number, total }] }`, func(_ scriptenv.Ctx) scriptenv.Binding {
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
				fn, ok := c.App.GetItem[financeinvoices.SearchInvoicesFunc]("finance_invoices", "services", "search_invoices")
				if !ok || fn == nil {
					return nil, errors.New("finance_invoices.services.search_invoices not available")
				}
				rows, err := fn(c.Context, tab, q, limit)
				if err != nil {
					return nil, err
				}
				results := make([]map[string]any, 0, len(rows))
				for _, r := range rows {
					results = append(results, map[string]any{
						"id":     r.ID,
						"kind":   r.Kind,
						"number": r.Number,
						"total":  r.Total.String(),
					})
				}
				return map[string]any{"results": results}, nil
			})
		})
	}
	if regHITL, ok := app.GetItem[llmassistant.RegisterHITLFunc]("llm_assistant", "services", "register_hitl"); ok && regHITL != nil {
		regHITL(llmassistant.HITLBinding{
			Name: "delete_draft_invoice",
			Doc:  "delete_draft_invoice({ id }) -> { deleted, id } // requires human approval",
			Run: func(ctx context.Context, a *core.App, _ *int64, args []any) (any, error) {
				id, err := requirePositiveID("delete_draft_invoice", args)
				if err != nil {
					return nil, err
				}
				fn, ok := a.GetItem[financeinvoices.DeleteDraftInvoiceFunc]("finance_invoices", "services", "delete_draft")
				if !ok || fn == nil {
					return nil, errors.New("finance_invoices.services.delete_draft not available")
				}
				if err := fn(ctx, id); err != nil {
					return nil, err
				}
				return map[string]any{"deleted": true, "id": id}, nil
			},
		})
		regHITL(llmassistant.HITLBinding{
			Name: "post_draft_invoice",
			Doc:  "post_draft_invoice({ id }) -> { posted_id } // requires human approval",
			Run: func(ctx context.Context, a *core.App, _ *int64, args []any) (any, error) {
				id, err := requirePositiveID("post_draft_invoice", args)
				if err != nil {
					return nil, err
				}
				fn, ok := a.GetItem[financeinvoices.PostDraftInvoiceFunc]("finance_invoices", "services", "post_draft")
				if !ok || fn == nil {
					return nil, errors.New("finance_invoices.services.post_draft not available")
				}
				postedID, err := fn(ctx, id)
				if err != nil {
					return nil, err
				}
				return map[string]any{"posted_id": postedID}, nil
			},
		})
		regHITL(llmassistant.HITLBinding{
			Name: "confirm_reset_posted_invoice_to_draft",
			Doc:  "confirm_reset_posted_invoice_to_draft({ id }) -> { draft_id } // requires human approval",
			Run: func(ctx context.Context, a *core.App, _ *int64, args []any) (any, error) {
				id, err := requirePositiveID("confirm_reset_posted_invoice_to_draft", args)
				if err != nil {
					return nil, err
				}
				fn, ok := a.GetItem[financeinvoices.ResetPostedInvoiceFunc]("finance_invoices", "services", "reset_posted_to_draft")
				if !ok || fn == nil {
					return nil, errors.New("finance_invoices.services.reset_posted_to_draft not available")
				}
				draftID, err := fn(ctx, id)
				if err != nil {
					return nil, err
				}
				return map[string]any{"draft_id": draftID}, nil
			},
		})
	}
	return nil
}

func requirePositiveID(name string, args []any) (int64, error) {
	if len(args) == 0 {
		return 0, errors.New(name + " requires { id }")
	}
	obj, ok := args[0].(map[string]any)
	if !ok {
		return 0, errors.New(name + " requires an object argument")
	}
	id, ok := asInt64(obj["id"])
	if !ok || id <= 0 {
		return 0, errors.New(name + " requires a positive id")
	}
	return id, nil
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
