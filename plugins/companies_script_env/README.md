# `lariv.companies_script_env`

`lariv.companies_script_env` (`v0.0.1`, fingerprint `ebaaf0b5-1a07-40a8-b0b6-1ca4bd516e33`) registers company CRUD and search bindings in `lariv.script_env` and the human-in-the-loop (HITL) `delete_company` binding in `lariv.script_env`.

## Lifecycle & Dependencies

```mermaid
flowchart TD
    HT["lariv.html_template"]
    CO["lariv.companies (provide, register)"]
    SE["lariv.script_env (register)"]

    R["Register: lariv.companies_script_env.register (Install)"]

    CO --> R
    SE --> R
    HT -.->|"plugin dep"| R

    R --> S1["script_env: create_company, update_company,<br/>get_company, search_companies"]
    R --> H1["script_env HITL: delete_company"]
```

- **Plugin dependencies**: `lariv.html_template` (`69594f49-91ea-45f2-8a28-a11051d81810`), `lariv.companies` (`332f61c9-30eb-4840-919e-6ed77db50542`), `lariv.script_env` (`78e58945-58c0-41e5-936b-2f3415654750`).
- **Phase dependencies** (`lariv.companies_script_env.register`, fingerprint `184d3c06-566d-4069-92eb-866b4e3ab878`): `companieslib.ProvideCompaniesPhaseMeta`, `companieslib.RegisterPhaseMeta`, and `scriptenvlib.RegisterPhaseMeta`.
- There is no `Provide` or `Run` phase.

## Bus Keys

The plugin publishes no bus keys of its own. All keys below are read from `core.App`:

| Bus Key | Go Type | Stage | Purpose |
| --- | --- | --- | --- |
| `script_env.services.register_contextual` | `scriptenv.RegisterContextualFunc` | Register (read) | Registers the 4 company script bindings (skipped if absent or nil) |
| `script_env.services.register_hitl` | `scriptenv.RegisterHITLFunc` | Register (read) | Registers `delete_company` (skipped if absent or nil) |
| `companies.services.create_company` | `companies.CreateCompanyFunc` | Call-time read | Creates a company record and returns its `ID` |
| `companies.services.update_company` | `companies.UpdateCompanyFunc` | Call-time read | Replaces a company record by `id` and returns its `ID` |
| `companies.services.get_company` | `companies.GetCompanyFunc` | Call-time read | Loads a single company record by `id` |
| `companies.services.search_companies` | `companies.SearchCompaniesFunc` | Call-time read | Searches companies by `query` and `limit` |
| `companies.services.delete_company` | `companies.DeleteCompanyFunc` | Call-time read | Deletes a company by `id` after human approval |

## Surface Area

### Lua Bindings (`lariv.*` in `script_env`)

All four bindings are contextual:

| Binding | Doc / Signature | Behavior |
| --- | --- | --- |
| `lariv.create_company` | `create_company({ name, address_line_1?, address_line_2?, city?, pincode?, state?, website?, gstin?, cin?, pan?, phone?, email? }) -> int` | Trims and requires `name`. Validates `state` against `companies.GSTStateChoices` and parses `phone` via `pgdb.ParsePhoneNumber`. Returns new company `ID`. |
| `lariv.update_company` | `update_company({ id, name, address_line_1?, address_line_2?, city?, pincode?, state?, website?, gstin?, cin?, pan?, phone?, email? }) -> int` | Requires positive `id` and non-blank `name`. Full replace; blank `state` clears it. Returns updated company `ID`. |
| `lariv.get_company` | `get_company({ id }) -> { id, name, address_line_1, address_line_2, city, pincode, state, website, gstin, cin, pan, phone, email }` | Requires positive `id`. Optional fields are `nil` when unset. |
| `lariv.search_companies` | `search_companies({ query?, limit? }) -> { results: [{ id, name, city, email, phone }] }` | Default `limit = 20`, capped at `50`. Non-positive/non-numeric `limit` keeps default `20`; non-nil non-object arg returns an error. |

### HITL Bindings (`script_env`)

| Binding | Doc / Signature | Behavior |
| --- | --- | --- |
| `delete_company` | `delete_company({ id }) -> { deleted, id }  // requires human approval` | Requires positive `id`, calls `companies.services.delete_company`, and returns `{ deleted: true, id }`. |

### Error Handling

- `Install(nil)` returns `"app is nil"`.
- Missing or non-map arguments return `"<name> requires an object argument"`.
- Missing, non-numeric, or `<= 0` IDs return `"<name> requires a positive company id"`.
- Blank `name` returns `"name is required"`.
- Unrecognized `state` returns `"select a state from the list"`.
- Invalid `phone` returns the error from `pgdb.ParsePhoneNumber`.
- Missing domain services return `"<bus_key> not available"`.

### Exported Go API (`plugins/companies_script_env/lib`)

- **Lifecycle**: `GetPlugin`, `RegisterPhaseMeta`, `RegisterPhase` (`Begin`, `End`).
- **Setup**: `Install(app *core.App) error`.

## Examples

The snippet below has a verified, runnable counterpart in [lib/example_test.go](./lib/example_test.go).

```go
app := &core.App{}
_ = scriptenv.Install(app)

city := "Pune"
app.SetItem(companies.CreateCompanyFunc(func(_ context.Context, input companies.CompanyWrite) (companies.Company, error) {
	fmt.Println("state:", *input.State)
	return companies.Company{ID: 7, Name: input.Name, State: input.State, City: input.City}, nil
}), "companies", "services", "create_company")
app.SetItem(companies.GetCompanyFunc(func(_ context.Context, id int64) (companies.Company, error) {
	state := "27"
	return companies.Company{ID: id, Name: "Acme", State: &state, City: &city}, nil
}), "companies", "services", "get_company")
app.SetItem(companies.SearchCompaniesFunc(func(_ context.Context, query string, limit int) ([]companies.Company, error) {
	return []companies.Company{{ID: 7, Name: query, City: &city}}, nil
}), "companies", "services", "search_companies")
app.SetItem(companies.DeleteCompanyFunc(func(_ context.Context, id int64) error {
	return nil
}), "companies", "services", "delete_company")

_ = companiesenv.Install(app)

reg, _ := app.GetItem[*scriptenv.Registry]("script_env", "registry")
res, err := scriptenv.Run(
	scriptenv.Ctx{Context: context.Background(), App: app},
	reg,
	`local id = lariv.create_company({ name = "Acme", state = "Maharashtra", city = "Pune" })
	 local c = lariv.get_company({ id = id })
	 local s = lariv.search_companies({ query = "Acme", limit = 10 })
	 return c.name .. ":" .. c.state .. ":" .. #s.results`,
	scriptenv.DefaultLimits,
)
fmt.Println("company:", res, "err:", err)

for _, b := range scriptenv.ListHITLBindings(app) {
	if b.Name == "delete_company" {
		out, err := b.Run(context.Background(), app, nil, []any{map[string]any{"id": int64(7)}})
		fmt.Println("hitl:", out, "err:", err)
	}
}
```

Output:

```text
state: 27
company: Acme:27:1 err: <nil>
hitl: map[deleted:true id:7] err: <nil>
```

## Key Design Decisions

- **Late service lookup & optional registrars**: Domain services are resolved per call from `c.App` (or `app` for HITL), and missing `script_env` registrars are silently skipped in `Install`.
- **Flexible GST state parsing**: `parseStateCode` checks `companies.GSTStateChoices` by full label, numeric code (leading zeros stripped), or state name after `" — "`, and also accepts legacy spellings `"ODISHA"` (`"21"`), `"PONDICHERRY"` (`"34"`), and `"ANDAMAN AND NICOBAR ISLANDS"` (`"35"`). Blank/whitespace clears `state` to `nil`.
- **Phone parsing default**: `optPhone` falls back to `"IN"` when `pgdb.DefaultPhoneCountry()` returns an empty string.
- **Full-replace updates & strict search args**: `update_company` replaces all writable fields. `search_companies` rejects non-nil non-object arguments and caps `limit` at `50`.
- **Integer coercion**: `asInt64` accepts `int64`, `int`, and `float64` (truncating fractional values).
- **Non-destructive `End`**: `RegisterPhase.End` is a no-op.
