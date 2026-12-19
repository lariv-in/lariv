# `lariv.transacting_party_script_env`

`lariv.transacting_party_script_env` (`v0.0.1`, fingerprint `488ef3c6-f42c-4861-ade8-e15dbe2bc529`) registers transacting-party CRUD and search bindings in `lariv.script_env` and the human-in-the-loop (HITL) `delete_transacting_party` binding in `lariv.script_env`.

## Lifecycle & Dependencies

```mermaid
flowchart TD
    HT["lariv.html_template"]
    TP["lariv.transacting_party (register)"]
    SE["lariv.script_env (register)"]

    R["Register: lariv.transacting_party_script_env.register (Install)"]

    TP --> R
    SE --> R
    HT -.->|"plugin dep"| R

    R --> S1["script_env: create_transacting_party, update_transacting_party,<br/>get_transacting_party, search_transacting_parties"]
    R --> H1["script_env HITL: delete_transacting_party"]
```

- **Plugin dependencies**: `lariv.html_template` (`69594f49-91ea-45f2-8a28-a11051d81810`), `lariv.transacting_party` (`7c277483-50aa-40cd-86ec-12a56c829a91`), `lariv.script_env` (`78e58945-58c0-41e5-936b-2f3415654750`).
- **Phase dependencies** (`lariv.transacting_party_script_env.register`, fingerprint `7a9e93d1-478c-4da8-a89c-43db514c0180`): `transactingpartylib.RegisterPhaseMeta`, `scriptenvlib.RegisterPhaseMeta`.
- There is no `Provide` or `Run` phase.

## Bus Keys

The plugin publishes no bus keys of its own. All keys below are read from `core.App`:

| Bus Key | Go Type | Stage | Purpose |
| --- | --- | --- | --- |
| `script_env.services.register_contextual` | `scriptenv.RegisterContextualFunc` | Register (read) | Registers the 4 transacting-party script bindings (skipped if absent or nil) |
| `script_env.services.register_hitl` | `scriptenv.RegisterHITLFunc` | Register (read) | Registers `delete_transacting_party` (skipped if absent or nil) |
| `transacting_party.services.create_transacting_party` | `party.CreateTransactingPartyFunc` | Call-time read | Creates (or returns existing) transacting party and returns its ID |
| `transacting_party.services.update_transacting_party` | `party.UpdateTransactingPartyFunc` | Call-time read | Updates a transacting party by ID and returns its ID |
| `transacting_party.services.get_transacting_party` | `party.GetTransactingPartyFunc` | Call-time read | Loads a single transacting party record by ID |
| `transacting_party.services.search_transacting_parties` | `party.SearchTransactingPartiesFunc` | Call-time read | Searches transacting parties by `query` and `limit` |
| `transacting_party.services.delete_transacting_party` | `party.DeleteTransactingPartyFunc` | Call-time read | Deletes a transacting party by ID after human approval |

## Surface Area

### Lua Bindings (`lariv.*` in `script_env`)

All four bindings are contextual:

| Binding | Doc / Signature | Behavior |
| --- | --- | --- |
| `lariv.create_transacting_party` | `create_transacting_party({ company_id?, individual_id? }) -> int` | Requires exactly one positive `company_id` or `individual_id`. GST state lives on the company or contact. Returns new or existing ID. |
| `lariv.update_transacting_party` | `update_transacting_party({ id, company_id?, individual_id? }) -> int` | Requires positive `id` and exactly one positive `company_id` or `individual_id`. Returns updated ID. |
| `lariv.get_transacting_party` | `get_transacting_party({ id }) -> { id, name, is_individual, company_id, individual_id }` | Requires positive `id`. Unset `company_id` / `individual_id` are `nil`. |
| `lariv.search_transacting_parties` | `search_transacting_parties({ query?, limit? }) -> { results: [{ id, name }] }` | Default `limit = 20`, capped at `50`. Non-positive/non-numeric `limit` keeps default `20`; non-nil non-object arg returns an error. |

### HITL Bindings (`script_env`)

| Binding | Doc / Signature | Behavior |
| --- | --- | --- |
| `delete_transacting_party` | `delete_transacting_party({ id }) -> { deleted, id }  // requires human approval` | Requires positive `id`, calls `transacting_party.services.delete_transacting_party`, and returns `{ deleted: true, id }`. |

### Error Handling

- `Install(nil)` returns `"app is nil"`.
- Missing or non-map arguments return `"<name> requires an object argument"`.
- Missing, non-numeric, or `<= 0` IDs return `"<name> requires a positive transacting party id"`.
- Providing neither or both of `company_id` and `individual_id` (as positive integers) returns `"select a company or a contact"`.
- Missing domain services return `"<bus_key> not available"`.

### Exported Go API (`plugins/transacting_party_script_env/lib`)

- **Lifecycle**: `GetPlugin`, `RegisterPhaseMeta`, `RegisterPhase` (`Begin`, `End`).
- **Setup**: `Install(app *core.App) error`.

## Examples

The snippet below has a verified, runnable counterpart in [lib/example_test.go](./lib/example_test.go).

```go
app := &core.App{}
_ = scriptenv.Install(app)

companyID := int64(4)
app.SetItem(party.CreateTransactingPartyFunc(func(_ context.Context, input party.TransactingPartyWrite) (int64, error) {
	return 11, nil
}), "transacting_party", "services", "create_transacting_party")
app.SetItem(party.GetTransactingPartyFunc(func(_ context.Context, id int64) (party.TransactingPartyRecord, error) {
	return party.TransactingPartyRecord{ID: id, Name: "Acme", IsIndividual: false, CompanyID: &companyID}, nil
}), "transacting_party", "services", "get_transacting_party")
app.SetItem(party.SearchTransactingPartiesFunc(func(_ context.Context, query string, limit int) ([]party.TransactingPartyRecord, error) {
	return []party.TransactingPartyRecord{{ID: 11, Name: "Acme"}}, nil
}), "transacting_party", "services", "search_transacting_parties")
app.SetItem(party.DeleteTransactingPartyFunc(func(_ context.Context, id int64) error {
	return nil
}), "transacting_party", "services", "delete_transacting_party")

_ = partyenv.Install(app)

reg, _ := app.GetItem[*scriptenv.Registry]("script_env", "registry")
res, err := scriptenv.Run(
	scriptenv.Ctx{Context: context.Background(), App: app},
	reg,
	`local id = lariv.create_transacting_party({ company_id = 4 })
	 local p = lariv.get_transacting_party({ id = id })
	 local s = lariv.search_transacting_parties({ query = "Acme", limit = 10 })
	 return p.name .. ":" .. p.company_id .. ":" .. tostring(p.is_individual) .. ":" .. #s.results`,
	scriptenv.DefaultLimits,
)
fmt.Println("party:", res, "err:", err)

for _, b := range scriptenv.ListHITLBindings(app) {
	if b.Name == "delete_transacting_party" {
		out, err := b.Run(context.Background(), app, nil, []any{map[string]any{"id": int64(11)}})
		fmt.Println("hitl:", out, "err:", err)
	}
}
```

Output:

```text
party: Acme:4:false:1 err: <nil>
hitl: map[deleted:true id:11] err: <nil>
```

## Key Design Decisions

- **Late service lookup & optional registrars**: Domain services are resolved per call from `c.App` (or `app` for HITL), and missing `script_env` registrars are silently skipped in `Install`.
- **Exclusive party reference**: `parsePartyWrite` enforces an XOR between positive `company_id` and positive `individual_id` so every transacting party links to exactly one company or contact (where GST state is stored).
- **Minimal search projection & strict search args**: `search_transacting_parties` returns only `{ id, name }` per row (use `get_transacting_party` for `is_individual`, `company_id`, `individual_id`), rejects non-nil non-object arguments, and caps `limit` at `50`.
- **Integer coercion**: `asInt64` accepts `int64`, `int`, and `float64` (truncating fractional values).
- **Non-destructive `End`**: `RegisterPhase.End` is a no-op.
