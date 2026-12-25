package lib

import (
	"context"
	"errors"
	"fmt"
	"html"
	"io"
	"strings"

	"github.com/a-h/templ"
	"github.com/lariv-in/lariv/core"
	hridcards "github.com/lariv-in/lariv/plugins/hr_id_cards/lib"
	scriptenv "github.com/lariv-in/lariv/plugins/script_env/lib"
)

// Install registers template-only ID card preference bindings in script_env.
// Signature keys and signature VNodes are explicitly forbidden.
func Install(app *core.App) error {
	if app == nil {
		return errors.New("app is nil")
	}
	if regCtx, ok := app.GetItem[scriptenv.RegisterContextualFunc]("script_env", "services", "register_contextual"); ok && regCtx != nil {
		regCtx("get_id_card_preferences", `get_id_card_preferences() -> { card_template, layout_template }`, func(_ scriptenv.Ctx) scriptenv.Binding {
			return scriptenv.Func(func(c scriptenv.Ctx, _ ...any) (any, error) {
				fn, ok := c.App.GetItem[hridcards.GetPreferencesFunc]("hr_id_cards", "services", "get_preferences")
				if !ok || fn == nil {
					return nil, errors.New("hr_id_cards.services.get_preferences not available")
				}
				p, err := fn(c.Context)
				if err != nil {
					return nil, err
				}
				return map[string]any{
					"card_template":   p.CardTemplate,
					"layout_template": p.LayoutTemplate,
				}, nil
			})
		})
	}
	regHITL, ok := app.GetItem[scriptenv.RegisterHITLFunc]("script_env", "services", "register_hitl")
	if !ok || regHITL == nil {
		return nil
	}
	return regHITL(scriptenv.HITLBinding{
		Name:   "update_id_card_preferences",
		Doc:    "update_id_card_preferences({ card_template?, layout_template? }) -> { card_template, layout_template }  // template-only; signature fields cannot be modified; requires human approval",
		Format: formatUpdateTemplatesHITL,
		Run: func(ctx context.Context, a *core.App, _ *int64, args []any) (any, error) {
			obj, err := parseTemplateObj(args)
			if err != nil {
				return nil, err
			}
			getFn, ok := a.GetItem[hridcards.GetPreferencesFunc]("hr_id_cards", "services", "get_preferences")
			if !ok || getFn == nil {
				return nil, errors.New("hr_id_cards.services.get_preferences not available")
			}
			updFn, ok := a.GetItem[hridcards.UpdatePreferencesFunc]("hr_id_cards", "services", "update_preferences")
			if !ok || updFn == nil {
				return nil, errors.New("hr_id_cards.services.update_preferences not available")
			}
			cur, err := getFn(ctx)
			if err != nil {
				return nil, err
			}
			if raw, exists := obj["card_template"]; exists {
				if raw == nil {
					cur.CardTemplate = ""
				} else if s, ok := raw.(string); ok {
					cur.CardTemplate = s
				} else {
					return nil, errors.New("card_template must be a string")
				}
			}
			if raw, exists := obj["layout_template"]; exists {
				if raw == nil {
					cur.LayoutTemplate = ""
				} else if s, ok := raw.(string); ok {
					cur.LayoutTemplate = s
				} else {
					return nil, errors.New("layout_template must be a string")
				}
			}
			saved, err := updFn(ctx, cur)
			if err != nil {
				return nil, err
			}
			return map[string]any{
				"card_template":   saved.CardTemplate,
				"layout_template": saved.LayoutTemplate,
			}, nil
		},
	})
}

func parseTemplateObj(args []any) (map[string]any, error) {
	if len(args) < 1 || args[0] == nil {
		return nil, errors.New("update_id_card_preferences requires an object argument")
	}
	obj, ok := args[0].(map[string]any)
	if !ok {
		return nil, errors.New("update_id_card_preferences requires an object argument")
	}
	for _, forbidden := range []string{"signing_key", "signature_vnode_id", "id_card_signing_key", "id_card_signature_vnode_id"} {
		if _, exists := obj[forbidden]; exists {
			return nil, fmt.Errorf("field %q cannot be modified via script_env", forbidden)
		}
	}
	return obj, nil
}

func formatUpdateTemplatesHITL(_ context.Context, _ *core.App, args []any) (templ.Component, error) {
	obj, err := parseTemplateObj(args)
	if err != nil {
		return nil, err
	}
	var b strings.Builder
	b.WriteString(`<div style="display:flex;flex-direction:column;gap:0.25rem;font-size:0.75rem;"><div style="font-weight:600;">Update ID card templates</div>`)
	for _, k := range []string{"card_template", "layout_template"} {
		if v, exists := obj[k]; exists {
			fmt.Fprintf(&b, `<div><span style="opacity:0.7;">%s: </span><span>%s</span></div>`, html.EscapeString(k), html.EscapeString(fmt.Sprintf("%d chars", len(fmt.Sprintf("%v", v)))))
		}
	}
	b.WriteString(`</div>`)
	content := b.String()
	return templ.ComponentFunc(func(_ context.Context, w io.Writer) error {
		_, err := io.WriteString(w, content)
		return err
	}), nil
}
