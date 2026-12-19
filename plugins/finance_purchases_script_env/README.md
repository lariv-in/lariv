# `lariv.finance_purchases_script_env`

`lariv.finance_purchases_script_env` (`v0.0.1`, fingerprint `56d0bd84-86e8-4ede-8428-84c11ad6a21a`) registers the read-only `search_purchases` Lua binding in `lariv.script_env` and the human-in-the-loop (HITL) `delete_draft_purchase` binding in `lariv.script_env`.

## Lifecycle & Dependencies

```mermaid
flowchart TD
    HT["lariv.html_template"]
    FP["lariv.finance_purchases (provide, register)"]
    SE["lariv.script_env (register)"]

    R["Register: lariv.finance_purchases_script_env.register (Install)"]

    FP --> R
    SE --> R
    HT -.->|"plugin dep"| R

    R --> S1["script_env: search_purchases"]
    R --> H1["script_env HITL: delete_draft_purchase"]
```

- **Plugin dependencies**: `lariv.html_template` (`69594f49-91ea-45f2-8a28-a11051d81810`), `lariv.finance_purchases` (`695a64db-1c3e-4a7d-8e02-ead58e788af0`), `lariv.script_env` (`78e58945-58c0-41e5-936b-2f3415654750`).
- **Phase dependencies** (`lariv.finance_purchases_script_env.register`, fingerprint `b53d5111-3886-479c-96fd-9305a6b6dd3d`): `financepurchaseslib.ProvidePhaseMeta`, `financepurchaseslib.RegisterPhaseMeta`, `scriptenvlib.RegisterPhaseMeta`.
- There is no `Provide` or `Run` phase.

## Bus Keys

The plugin publishes no bus keys of its own. All keys below are read from `core.App`:

| Bus Key | Go Type | Stage | Purpose |
| --- | --- | --- | --- |
| `script_env.services.register_contextual` | `scriptenv.RegisterContextualFunc` | Register (read) | Registers `search_purchases` (skipped if absent or nil) |
| `script_env.services.register_hitl` | `scriptenv.RegisterHITLFunc` | Register (read) | Registers `delete_draft_purchase` (skipped if absent or nil) |
| `finance_purchases.services.search_purchases` | `financepurchases.SearchPurchasesFunc` | Call-time read | Lists purchase summaries for a tab/query/limit |
| `finance_purchases.services.delete_draft` | `financepurchases.DeleteDraftPurchaseFunc` | Call-time read | Deletes a draft purchase after human approval |

## Surface Area

### Lua Binding (`lariv.*` in `script_env`)

| Binding | Doc / Signature | Behavior |
| --- | --- | --- |
| `lariv.search_purchases` | `search_purchases({ tab?, query?, limit? }) -> { results: [{ id, kind, internal_number, number, total }] }` | Contextual, read-only binding. Defaults `limit` to `20`; non-object/`nil` args or non-positive/non-numeric `limit` keep defaults. `total` is stringified via `r.Total.String()`. |

### HITL Binding (`script_env`)

| Binding | Doc / Signature | Behavior |
| --- | --- | --- |
| `delete_draft_purchase` | `delete_draft_purchase({ id }) -> { deleted, id } // requires human approval` | Validates `{ id }` is an object with positive numeric `id`, calls `finance_purchases.services.delete_draft`, and returns `{ deleted: true, id }`. |

### Error Handling

- `Install(nil)` returns `"app is nil"`.
- `delete_draft_purchase` returns:
  - `"delete_draft_purchase requires { id }"` when called with no arguments.
  - `"delete_draft_purchase requires an object argument"` when `args[0]` is not `map[string]any`.
  - `"delete_draft_purchase requires a positive id"` when `id` is missing, non-numeric, or `<= 0`.
- Missing domain services return `"<bus_key> not available"`.

### Exported Go API (`plugins/finance_purchases_script_env/lib`)

- **Lifecycle**: `GetPlugin`, `RegisterPhaseMeta`, `RegisterPhase` (`Begin`, `End`).
- **Setup**: `Install(app *core.App) error`.

## Examples

The snippet below has a verified, runnable counterpart in [lib/example_test.go](./lib/example_test.go).

```go
app := &core.App{}
_ = scriptenv.Install(app)

app.SetItem(financepurchases.SearchPurchasesFunc(func(_ context.Context, tab, query string, limit int) ([]financepurchases.PurchaseSummary, error) {
	return []financepurchases.PurchaseSummary{
		{ID: 12, Kind: tab, InternalNumber: "PUR-1", Number: query, Total: formula.DecimalFromInt(590)},
	}, nil
}), "finance_purchases", "services", "search_purchases")
app.SetItem(financepurchases.DeleteDraftPurchaseFunc(func(_ context.Context, id int64) error {
	fmt.Println("deleted draft purchase:", id)
	return nil
}), "finance_purchases", "services", "delete_draft")

_ = financepurchasesenv.Install(app)

reg, _ := app.GetItem[*scriptenv.Registry]("script_env", "registry")
res, err := scriptenv.Run(
	scriptenv.Ctx{Context: context.Background(), App: app},
	reg,
	`local s = lariv.search_purchases({ tab = "posted", query = "VEND-9" })
	 return s.results[1].internal_number .. ":" .. s.results[1].total`,
	scriptenv.DefaultLimits,
)
fmt.Println("purchase:", res, "err:", err)

for _, b := range scriptenv.ListHITLBindings(app) {
	if b.Name == "delete_draft_purchase" {
		out, err := b.Run(context.Background(), app, nil, []any{map[string]any{"id": int64(12)}})
		fmt.Println("hitl:", out, "err:", err)
	}
}
```

Output:

```text
purchase: PUR-1:590 err: <nil>
deleted draft purchase: 12
hitl: map[deleted:true id:12] err: <nil>
```

## Key Design Decisions

- **Late service lookup & optional registrars**: Domain services are resolved from the bus per invocation, and missing `script_env` registrars are silently skipped in `Install`.
- **Precision-preserving string total**: `total` is converted with `r.Total.String()` so exact decimal precision survives Lua's floating-point number representation.
- **Permissive `search_purchases` args**: Non-object/`nil` arguments and non-positive/non-numeric `limit` values silently keep defaults (`tab = ""`, `query = ""`, `limit = 20`).
- **Numeric coercion**: `asInt64` accepts `int64`, `int`, and `float64` (converting `float64` with `int64(n)` without checking integrality).
- **Non-destructive `End`**: `RegisterPhase.End` is a no-op.
