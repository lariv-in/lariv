# `lariv.finance_products_script_env`

`lariv.finance_products_script_env` (`v0.0.1`, fingerprint `8b1e373e-09b8-477f-900a-2a6eb599b7df`) registers the read-only `get_product` Lua binding in `lariv.script_env`.

It does not depend on `lariv.html_template` or `lariv.llm_assistant` and registers no HITL bindings.

## Lifecycle & Dependencies

```mermaid
flowchart TD
    FP["lariv.finance_products (register)"]
    SE["lariv.script_env (register)"]

    R["Register: lariv.finance_products_script_env.register (Install)"]

    FP --> R
    SE --> R

    R --> S1["script_env: get_product"]
```

- **Plugin dependencies**: `lariv.finance_products` (`32987a82-435d-4899-8d88-5c2e41fe37a4`), `lariv.script_env` (`78e58945-58c0-41e5-936b-2f3415654750`).
- **Phase dependencies** (`lariv.finance_products_script_env.register`, fingerprint `c020b9c7-ea4e-49db-9cf2-80e918e873e4`): `financeproductslib.RegisterPhaseMeta` and `scriptenvlib.RegisterPhaseMeta`.
- There is no `Provide` or `Run` phase.

## Bus Keys

The plugin publishes no bus keys of its own. All keys below are read from `core.App`:

| Bus Key | Go Type | Stage | Purpose |
| --- | --- | --- | --- |
| `script_env.services.register_contextual` | `scriptenv.RegisterContextualFunc` | Register (read) | Registers `get_product` (skipped if absent or nil) |
| `finance_products.services.get_product` | `financeproducts.GetProductFunc` | Call-time read | Loads a product record by ID |

## Surface Area

### Lua Binding (`lariv.*` in `script_env`)

| Binding | Doc / Signature | Behavior |
| --- | --- | --- |
| `lariv.get_product` | `get_product({ id }) -> { id, name, product_kind, sales_price_formula }` | Contextual, read-only binding. Validates `{ id }` is an object with positive numeric `id`, calls `finance_products.services.get_product`, and returns the projected map with `product_kind` converted to `string`. |

### Error Handling

- `Install(nil)` returns `"app is nil"`.
- `get_product` returns:
  - `"get_product requires { id }"` when called with no arguments.
  - `"get_product requires an object argument"` when `args[0]` is not `map[string]any`.
  - `"get_product requires a positive id"` when `id` is missing, non-numeric, or `<= 0`.
  - `"finance_products.services.get_product not available"` when the domain service is absent or nil.

### Exported Go API (`plugins/finance_products_script_env/lib`)

- **Lifecycle**: `GetPlugin`, `RegisterPhaseMeta`, `RegisterPhase` (`Begin`, `End`).
- **Setup**: `Install(app *core.App) error`.

## Examples

The snippet below has a verified, runnable counterpart in [lib/example_test.go](./lib/example_test.go).

```go
app := &core.App{}
_ = scriptenv.Install(app)
app.SetItem(financeproducts.GetProductFunc(func(_ context.Context, id int64) (financeproducts.Product, error) {
	return financeproducts.Product{
		ID:                id,
		Name:              "Consulting",
		ProductKind:       "service",
		SalesPriceFormula: "rate * qty",
	}, nil
}), "finance_products", "services", "get_product")

_ = financeproductsenv.Install(app)

reg, _ := app.GetItem[*scriptenv.Registry]("script_env", "registry")
res, err := scriptenv.Run(
	scriptenv.Ctx{Context: context.Background(), App: app},
	reg,
	`local p = lariv.get_product({ id = 3 })
	 return p.name .. " (" .. p.product_kind .. "): " .. p.sales_price_formula`,
	scriptenv.DefaultLimits,
)
fmt.Println("product:", res, "err:", err)
```

Output:

```text
product: Consulting (service): rate * qty err: <nil>
```

## Key Design Decisions

- **Read-only projection**: Exposes only `id`, `name`, `product_kind`, and `sales_price_formula` (omitting timestamps, `Remarks`, `HSNCode`, and `Variables`).
- **Late service lookup & optional registrar**: Resolves `finance_products.services.get_product` on each invocation and silently skips registration when `script_env.services.register_contextual` is absent or nil.
- **Numeric coercion**: `asInt64` accepts `int64`, `int`, and `float64` (converting `float64` with `int64(n)` without checking integrality).
- **Non-destructive `End`**: `RegisterPhase.End` is a no-op.
