# `lariv.finance_taxes_script_env`

`lariv.finance_taxes_script_env` (`v0.0.1`, fingerprint `1c42c41e-d241-4c47-b694-cff1a201a281`) registers the read-only `list_taxes` Lua binding in `lariv.script_env`.

It does not depend on `lariv.html_template` or `lariv.llm_assistant` and registers no HITL bindings.

## Lifecycle & Dependencies

```mermaid
flowchart TD
    FT["lariv.finance_taxes (register)"]
    SE["lariv.script_env (register)"]

    R["Register: lariv.finance_taxes_script_env.register (Install)"]

    FT --> R
    SE --> R

    R --> S1["script_env: list_taxes"]
```

- **Plugin dependencies**: `lariv.finance_taxes` (`9559bb24-fe18-4ee4-a0a2-2c912eb1f31a`), `lariv.script_env` (`78e58945-58c0-41e5-936b-2f3415654750`).
- **Phase dependencies** (`lariv.finance_taxes_script_env.register`, fingerprint `2f6ad1d0-0e69-4ae9-a37a-870c33256cdb`): `financetaxeslib.RegisterPhaseMeta` and `scriptenvlib.RegisterPhaseMeta`.
- There is no `Provide` or `Run` phase.

## Bus Keys

The plugin publishes no bus keys of its own. All keys below are read from `core.App`:

| Bus Key | Go Type | Stage | Purpose |
| --- | --- | --- | --- |
| `script_env.services.register_contextual` | `scriptenv.RegisterContextualFunc` | Register (read) | Registers `list_taxes` (skipped if absent or nil) |
| `finance_taxes.services.load_all_taxes` | `financetaxes.LoadAllTaxesFunc` | Call-time read | Loads all tax definitions |

## Surface Area

### Lua Binding (`lariv.*` in `script_env`)

| Binding | Doc / Signature | Behavior |
| --- | --- | --- |
| `lariv.list_taxes` | `list_taxes() -> { results: [{ id, name, percentage, tax_type }] }` | Contextual, read-only binding. Ignores any arguments, calls `finance_taxes.services.load_all_taxes`, stringifies `percentage` via `t.Percentage.String()`, and converts `tax_type` to `string`. |

### Error Handling

- `Install(nil)` returns `"app is nil"`.
- `list_taxes` returns `"finance_taxes.services.load_all_taxes not available"` when the domain service is absent or nil, or propagates any error returned by `load_all_taxes`.

### Exported Go API (`plugins/finance_taxes_script_env/lib`)

- **Lifecycle**: `GetPlugin`, `RegisterPhaseMeta`, `RegisterPhase` (`Begin`, `End`).
- **Setup**: `Install(app *core.App) error`.

## Examples

The snippet below has a verified, runnable counterpart in [lib/example_test.go](./lib/example_test.go).

```go
app := &core.App{}
_ = scriptenv.Install(app)
app.SetItem(financetaxes.LoadAllTaxesFunc(func(_ context.Context) ([]financetaxes.Tax, error) {
	return []financetaxes.Tax{
		{ID: 1, Name: "GST 18%", Percentage: formula.DecimalFromInt(18), TaxType: "levied"},
	}, nil
}), "finance_taxes", "services", "load_all_taxes")

_ = financetaxesenv.Install(app)

reg, _ := app.GetItem[*scriptenv.Registry]("script_env", "registry")
res, err := scriptenv.Run(
	scriptenv.Ctx{Context: context.Background(), App: app},
	reg,
	`local t = lariv.list_taxes().results[1]
	 return t.name .. " " .. t.percentage .. "% (" .. t.tax_type .. ")"`,
	scriptenv.DefaultLimits,
)
fmt.Println("tax:", res, "err:", err)
```

Output:

```text
tax: GST 18% 18% (levied) err: <nil>
```

## Key Design Decisions

- **Precision-preserving string percentage**: `percentage` is converted via `t.Percentage.String()` so exact decimal precision survives Lua's floating-point number representation.
- **Late service lookup & optional registrar**: Resolves `finance_taxes.services.load_all_taxes` on each invocation and silently skips registration when `script_env.services.register_contextual` is absent or nil.
- **No arguments required**: Any arguments passed to `list_taxes` are ignored, and `results` is always initialized as a non-nil slice (`make([]map[string]any, 0, len(taxes))`).
- **Non-destructive `End`**: `RegisterPhase.End` is a no-op.
