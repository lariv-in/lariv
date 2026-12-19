# `lariv.finance_accounts_script_env`

`lariv.finance_accounts_script_env` (`v0.0.1`, fingerprint `6915cc53-7be5-4674-b189-73ae292a3116`) registers finance account bindings in `lariv.script_env` and a human-in-the-loop (HITL) journal entry deletion binding in `lariv.script_env`.

## Lifecycle & Dependencies

```mermaid
flowchart TD
    HT["lariv.html_template"]
    FA["lariv.finance_accounts (provide, register)"]
    SE["lariv.script_env (register)"]

    R["Register: lariv.finance_accounts_script_env.register (Install)"]

    FA --> R
    SE --> R
    HT -.->|"plugin dep"| R

    R --> S1["script_env: account_balance"]
    R --> H1["script_env HITL: confirm_delete_journal_entry"]
```

- **Plugin dependencies**: `lariv.html_template` (`69594f49-91ea-45f2-8a28-a11051d81810`), `lariv.finance_accounts` (`aead75db-d96a-4b23-aa6b-258a52e758b9`), `lariv.script_env` (`78e58945-58c0-41e5-936b-2f3415654750`).
- **Phase dependencies** (`lariv.finance_accounts_script_env.register`, fingerprint `3bc9322f-33ea-4859-bb18-4c804936e676`): `financeaccountslib.ProvidePhaseMeta`, `financeaccountslib.RegisterPhaseMeta`, `scriptenvlib.RegisterPhaseMeta`.
- There is no `Provide` or `Run` phase.

## Bus Keys

The plugin publishes no bus keys of its own. All keys below are read from `core.App`:

| Bus Key | Go Type | Stage | Purpose |
| --- | --- | --- | --- |
| `script_env.services.register_contextual` | `scriptenv.RegisterContextualFunc` | Register (read) | Registers `account_balance` (skipped if absent or nil) |
| `script_env.services.register_hitl` | `scriptenv.RegisterHITLFunc` | Register (read) | Registers `confirm_delete_journal_entry` (skipped if absent or nil) |
| `finance_accounts.services.account_balance` | `financeaccounts.AccountBalanceFunc` | Call-time read | Computes the decimal balance for an account ID |
| `finance_accounts.services.delete_mutable_journal_entry` | `financeaccounts.DeleteMutableJournalEntryFunc` | Call-time read | Deletes a mutable journal entry after human approval |

## Surface Area

### Lua Binding (`lariv.*` in `script_env`)

| Binding | Doc / Signature | Behavior |
| --- | --- | --- |
| `lariv.account_balance` | `account_balance({ id }) -> string` | Contextual binding. Validates `{ id }` is an object with positive numeric `id`, calls `finance_accounts.services.account_balance`, and returns `bal.String()`. |

### HITL Binding (`script_env`)

| Binding | Doc / Signature | Behavior |
| --- | --- | --- |
| `confirm_delete_journal_entry` | `confirm_delete_journal_entry({ id }) -> { deleted, id } // requires human approval` | Validates `{ id }` is an object with positive numeric `id`, calls `finance_accounts.services.delete_mutable_journal_entry`, and returns `{ deleted: true, id }`. |

### Error Handling

- `Install(nil)` returns `"app is nil"`.
- Both bindings return:
  - `"<name> requires { id }"` when called with no arguments.
  - `"<name> requires an object argument"` when `args[0]` is not `map[string]any`.
  - `"<name> requires a positive id"` when `id` is missing, non-numeric, or `<= 0`.
  - `"<bus_key> not available"` when the underlying domain service is absent or nil.

### Exported Go API (`plugins/finance_accounts_script_env/lib`)

- **Lifecycle**: `GetPlugin`, `RegisterPhaseMeta`, `RegisterPhase` (`Begin`, `End`).
- **Setup**: `Install(app *core.App) error`.

## Examples

The snippet below has a verified, runnable counterpart in [lib/example_test.go](./lib/example_test.go).

```go
app := &core.App{}
_ = scriptenv.Install(app)

app.SetItem(financeaccounts.AccountBalanceFunc(func(_ context.Context, id int64) (formula.Decimal, error) {
	return formula.DecimalFromInt(1250), nil
}), "finance_accounts", "services", "account_balance")
app.SetItem(financeaccounts.DeleteMutableJournalEntryFunc(func(_ context.Context, id int64) error {
	fmt.Println("deleted journal entry:", id)
	return nil
}), "finance_accounts", "services", "delete_mutable_journal_entry")

_ = financeaccountsenv.Install(app)

reg, _ := app.GetItem[*scriptenv.Registry]("script_env", "registry")
bal, err := scriptenv.Run(
	scriptenv.Ctx{Context: context.Background(), App: app},
	reg,
	`return lariv.account_balance({ id = 7 })`,
	scriptenv.DefaultLimits,
)
fmt.Println("balance:", bal, "err:", err)

for _, b := range scriptenv.ListHITLBindings(app) {
	if b.Name == "confirm_delete_journal_entry" {
		res, err := b.Run(context.Background(), app, nil, []any{map[string]any{"id": int64(9)}})
		fmt.Println("hitl:", res, "err:", err)
	}
}
```

Output:

```text
balance: 1250 err: <nil>
deleted journal entry: 9
hitl: map[deleted:true id:9] err: <nil>
```

## Key Design Decisions

- **Late service lookup**: Domain services are resolved from the bus on each call rather than captured in `Install`, keeping registration order-independent in unit tests and partial boots.
- **Optional registrars**: If `script_env.services.register_contextual` or `script_env.services.register_hitl` is missing or nil, `Install` silently skips that half without returning an error.
- **Decimal string return**: `account_balance` returns `bal.String()` so exact decimal precision survives Lua's floating-point number representation.
- **Numeric coercion**: `asInt64` accepts `int64`, `int`, and `float64` (converting `float64` with `int64(n)` without checking integrality).
- **Non-destructive `End`**: `RegisterPhase.End` is a no-op.
