package lib

import (
	"errors"

	"github.com/lariv-in/lariv/core"
	financetaxes "github.com/lariv-in/lariv/plugins/finance_taxes/lib"
	scriptenv "github.com/lariv-in/lariv/plugins/script_env/lib"
)

// Install registers the contextual, read-only list_taxes Lua binding in
// script_env. If script_env.services.register_contextual is absent or nil,
// Install returns nil without registering anything; a nil app returns an error.
func Install(app *core.App) error {
	if app == nil {
		return errors.New("app is nil")
	}
	if regCtx, ok := app.GetItem[scriptenv.RegisterContextualFunc]("script_env", "services", "register_contextual"); ok && regCtx != nil {
		regCtx("list_taxes", `list_taxes() -> { results: [{ id, name, percentage, tax_type }] }`, func(_ scriptenv.Ctx) scriptenv.Binding {
			return scriptenv.Func(func(c scriptenv.Ctx, _ ...any) (any, error) {
				fn, ok := c.App.GetItem[financetaxes.LoadAllTaxesFunc]("finance_taxes", "services", "load_all_taxes")
				if !ok || fn == nil {
					return nil, errors.New("finance_taxes.services.load_all_taxes not available")
				}
				taxes, err := fn(c.Context)
				if err != nil {
					return nil, err
				}
				results := make([]map[string]any, 0, len(taxes))
				for _, t := range taxes {
					results = append(results, map[string]any{
						"id":         t.ID,
						"name":       t.Name,
						"percentage": t.Percentage.String(),
						"tax_type":   string(t.TaxType),
					})
				}
				return map[string]any{"results": results}, nil
			})
		})
	}
	return nil
}
