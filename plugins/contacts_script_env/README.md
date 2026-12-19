# `lariv.contacts_script_env`

`lariv.contacts_script_env` (`v0.0.1`, fingerprint `c0cbb086-2583-4952-a19a-c2acc7a267be`) registers contact CRUD and search bindings in `lariv.script_env` and the human-in-the-loop (HITL) `delete_contact` binding in `lariv.script_env`.

## Lifecycle & Dependencies

```mermaid
flowchart TD
    HT["lariv.html_template"]
    CT["lariv.contacts (register)"]
    SE["lariv.script_env (register)"]

    R["Register: lariv.contacts_script_env.register (Install)"]

    CT --> R
    SE --> R
    HT -.->|"plugin dep"| R

    R --> S1["script_env: create_contact, update_contact,<br/>get_contact, search_contacts"]
    R --> H1["script_env HITL: delete_contact"]
```

- **Plugin dependencies**: `lariv.html_template` (`69594f49-91ea-45f2-8a28-a11051d81810`), `lariv.contacts` (`d5be0c53-600e-45c9-9299-646209a8d13e`), `lariv.script_env` (`78e58945-58c0-41e5-936b-2f3415654750`).
- **Phase dependencies** (`lariv.contacts_script_env.register`, fingerprint `38cfc340-7d17-48fc-8f97-330bfd872a5c`): `contactslib.RegisterPhaseMeta`, and `scriptenvlib.RegisterPhaseMeta`.
- There is no `Provide` or `Run` phase.

## Bus Keys

The plugin publishes no bus keys of its own. All keys below are read from `core.App`:

| Bus Key | Go Type | Stage | Purpose |
| --- | --- | --- | --- |
| `script_env.services.register_contextual` | `scriptenv.RegisterContextualFunc` | Register (read) | Registers the 4 contact script bindings (skipped if absent or nil) |
| `script_env.services.register_hitl` | `scriptenv.RegisterHITLFunc` | Register (read) | Registers `delete_contact` (skipped if absent or nil) |
| `contacts.services.create_contact` | `contacts.CreateContactFunc` | Call-time read | Creates a contact record and returns its `ID` |
| `contacts.services.update_contact` | `contacts.UpdateContactFunc` | Call-time read | Replaces a contact record by `id` and returns its `ID` |
| `contacts.services.get_contact` | `contacts.GetContactFunc` | Call-time read | Loads a single contact record by `id` |
| `contacts.services.search_contacts` | `contacts.SearchContactsFunc` | Call-time read | Searches contacts by `query` and `limit` |
| `contacts.services.delete_contact` | `contacts.DeleteContactFunc` | Call-time read | Deletes a contact by `id` after human approval |

## Surface Area

### Lua Bindings (`lariv.*` in `script_env`)

All four bindings are contextual:

| Binding | Doc / Signature | Behavior |
| --- | --- | --- |
| `lariv.create_contact` | `create_contact({ name, company_id?, email?, phone?, is_primary? }) -> int` | Trims and requires `name`. Parses `phone` via `pgdb.ParsePhoneNumber`. Returns new contact `ID`. |
| `lariv.update_contact` | `update_contact({ id, name, company_id?, email?, phone?, is_primary? }) -> int` | Requires positive `id` and non-blank `name`. Full replace. Returns updated contact `ID`. |
| `lariv.get_contact` | `get_contact({ id }) -> { id, company_id, name, email, phone, is_primary }` | Requires positive `id`. Optional fields are `nil` when unset. |
| `lariv.search_contacts` | `search_contacts({ query?, limit? }) -> { results: [{ id, company_id, name, email, phone, is_primary }] }` | Default `limit = 20`, capped at `50`. Non-positive/non-numeric `limit` keeps default `20`; non-nil non-object arg returns an error. |

### HITL Bindings (`script_env`)

| Binding | Doc / Signature | Behavior |
| --- | --- | --- |
| `delete_contact` | `delete_contact({ id }) -> { deleted, id }  // requires human approval` | Requires positive `id`, calls `contacts.services.delete_contact`, and returns `{ deleted: true, id }`. |

### Error Handling

- `Install(nil)` returns `"app is nil"`.
- Missing or non-map arguments return `"<name> requires an object argument"`.
- Missing, non-numeric, or `<= 0` IDs return `"<name> requires a positive contact id"`.
- Blank `name` returns `"name is required"`.
- Invalid `phone` returns the error from `pgdb.ParsePhoneNumber`.
- Missing domain services return `"<bus_key> not available"`.

### Exported Go API (`plugins/contacts_script_env/lib`)

- **Lifecycle**: `GetPlugin`, `RegisterPhaseMeta`, `RegisterPhase` (`Begin`, `End`).
- **Setup**: `Install(app *core.App) error`.

## Examples

The snippet below has a verified, runnable counterpart in [lib/example_test.go](./lib/example_test.go).

```go
app := &core.App{}
_ = scriptenv.Install(app)

companyID := int64(4)
app.SetItem(contacts.CreateContactFunc(func(_ context.Context, input contacts.ContactWrite) (contacts.Contact, error) {
	return contacts.Contact{ID: 9, Name: input.Name, CompanyID: input.CompanyID, IsPrimary: input.IsPrimary}, nil
}), "contacts", "services", "create_contact")
app.SetItem(contacts.GetContactFunc(func(_ context.Context, id int64) (contacts.Contact, error) {
	return contacts.Contact{ID: id, CompanyID: &companyID, Name: "Ada", IsPrimary: true}, nil
}), "contacts", "services", "get_contact")
app.SetItem(contacts.SearchContactsFunc(func(_ context.Context, query string, limit int) ([]contacts.Contact, error) {
	return []contacts.Contact{{ID: 9, CompanyID: &companyID, Name: query, IsPrimary: true}}, nil
}), "contacts", "services", "search_contacts")
app.SetItem(contacts.DeleteContactFunc(func(_ context.Context, id int64) error {
	return nil
}), "contacts", "services", "delete_contact")

_ = contactsenv.Install(app)

reg, _ := app.GetItem[*scriptenv.Registry]("script_env", "registry")
res, err := scriptenv.Run(
	scriptenv.Ctx{Context: context.Background(), App: app},
	reg,
	`local id = lariv.create_contact({ name = "Ada", company_id = 4, is_primary = true })
	 local c = lariv.get_contact({ id = id })
	 local s = lariv.search_contacts({ query = "Ada", limit = 10 })
	 return c.name .. ":" .. c.company_id .. ":" .. tostring(c.is_primary) .. ":" .. #s.results`,
	scriptenv.DefaultLimits,
)
fmt.Println("contact:", res, "err:", err)

for _, b := range scriptenv.ListHITLBindings(app) {
	if b.Name == "delete_contact" {
		out, err := b.Run(context.Background(), app, nil, []any{map[string]any{"id": int64(9)}})
		fmt.Println("hitl:", out, "err:", err)
	}
}
```

Output:

```text
contact: Ada:4:true:1 err: <nil>
hitl: map[deleted:true id:9] err: <nil>
```

## Key Design Decisions

- **Late service lookup & optional registrars**: Domain services are resolved per call from `c.App` (or `app` for HITL), and missing `script_env` registrars are silently skipped in `Install`.
- **Silent handling of invalid `company_id`**: In `parseContactWrite`, a non-positive or non-numeric `company_id` is ignored (left `nil`) rather than raising a validation error; existence checks live in `lariv.contacts`.
- **Phone parsing default**: `optPhone` falls back to `"IN"` when `pgdb.DefaultPhoneCountry()` returns an empty string.
- **Full-replace updates & strict search args**: `update_contact` replaces all writable fields. `search_contacts` rejects non-nil non-object arguments and caps `limit` at `50`.
- **Integer coercion**: `asInt64` accepts `int64`, `int`, and `float64` (truncating fractional values).
- **Non-destructive `End`**: `RegisterPhase.End` is a no-op.
