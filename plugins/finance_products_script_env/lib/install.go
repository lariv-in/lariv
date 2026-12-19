package lib

import (
	"errors"

	"github.com/lariv-in/lariv/core"
	financeproducts "github.com/lariv-in/lariv/plugins/finance_products/lib"
	scriptenv "github.com/lariv-in/lariv/plugins/script_env/lib"
)

// Install registers the contextual, read-only get_product Lua binding in
// script_env. If script_env.services.register_contextual is absent or nil,
// Install returns nil without registering anything; a nil app returns an error.
func Install(app *core.App) error {
	if app == nil {
		return errors.New("app is nil")
	}
	if regCtx, ok := app.GetItem[scriptenv.RegisterContextualFunc]("script_env", "services", "register_contextual"); ok && regCtx != nil {
		regCtx("get_product", `get_product({ id }) -> { id, name, product_kind, sales_price_formula }`, func(_ scriptenv.Ctx) scriptenv.Binding {
			return scriptenv.Func(func(c scriptenv.Ctx, args ...any) (any, error) {
				if len(args) == 0 {
					return nil, errors.New("get_product requires { id }")
				}
				obj, ok := args[0].(map[string]any)
				if !ok {
					return nil, errors.New("get_product requires an object argument")
				}
				id, ok := asInt64(obj["id"])
				if !ok || id <= 0 {
					return nil, errors.New("get_product requires a positive id")
				}
				fn, ok := c.App.GetItem[financeproducts.GetProductFunc]("finance_products", "services", "get_product")
				if !ok || fn == nil {
					return nil, errors.New("finance_products.services.get_product not available")
				}
				p, err := fn(c.Context, id)
				if err != nil {
					return nil, err
				}
				return map[string]any{
					"id":                  p.ID,
					"name":                p.Name,
					"product_kind":        string(p.ProductKind),
					"sales_price_formula": p.SalesPriceFormula,
				}, nil
			})
		})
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
