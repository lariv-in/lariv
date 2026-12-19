# `lariv.crm_script_env`

`lariv.crm_script_env` (`v0.0.1`, fingerprint `8de47201-7ac1-4fb8-9568-d2f8ff9b9a42`) registers lead, lead-update, and lead-tag bindings in `lariv.script_env` and human-in-the-loop (HITL) delete bindings in `lariv.script_env`.

## Lifecycle & Dependencies

```mermaid
flowchart TD
    HT["lariv.html_template"]
    CRM["lariv.crm (register)"]
    SE["lariv.script_env (register)"]

    R["Register: lariv.crm_script_env.register (Install)"]

    CRM --> R
    SE --> R
    HT -.->|"plugin dep"| R

    R --> S1["script_env: 10 lead, 4 lead-update,<br/>and 4 lead-tag bindings"]
    R --> H1["script_env HITL: delete_lead,<br/>delete_lead_update, delete_lead_tag"]
```

- **Plugin dependencies**: `lariv.html_template` (`69594f49-91ea-45f2-8a28-a11051d81810`), `lariv.crm` (`55507b4a-b9a6-4f14-a091-a3b994408113`), `lariv.script_env` (`78e58945-58c0-41e5-936b-2f3415654750`).
- **Phase dependencies** (`lariv.crm_script_env.register`, fingerprint `cb396397-91ff-4e7b-ab22-1427d880efa6`): `crmlib.RegisterPhaseMeta`, and `scriptenvlib.RegisterPhaseMeta`.
- There is no `Provide` or `Run` phase.

## Bus Keys

The plugin publishes no bus keys of its own. All keys below are read from `core.App`:

| Bus Key | Go Type | Stage | Purpose |
| --- | --- | --- | --- |
| `script_env.services.register_contextual` | `scriptenv.RegisterContextualFunc` | Register (read) | Registers the 18 CRM script bindings (skipped if absent or nil) |
| `script_env.services.register_hitl` | `scriptenv.RegisterHITLFunc` | Register (read) | Registers the 3 HITL delete bindings (skipped if absent or nil) |
| `crm.services.create_lead` | `crm.CreateLeadFunc` | Call-time read | Creates a lead and returns its ID |
| `crm.services.update_lead` | `crm.UpdateLeadFunc` | Call-time read | Updates a lead by ID and returns its ID |
| `crm.services.get_lead` | `crm.GetLeadFunc` | Call-time read | Loads a lead record by ID |
| `crm.services.search_leads` | `crm.SearchLeadsFunc` | Call-time read | Searches leads by query, status, and limit |
| `crm.services.convert_lead` | `crm.ConvertLeadFunc` | Call-time read | Converts a lead and returns the converted-lead ID |
| `crm.services.fail_lead` | `crm.FailLeadFunc` | Call-time read | Fails a lead with optional reason and returns the failed-lead ID |
| `crm.services.reactivate_lead` | `crm.ReactivateLeadFunc` | Call-time read | Reactivates a lead by ID |
| `crm.services.delete_lead` | `crm.DeleteLeadFunc` | Call-time read | Deletes a lead after human approval |
| `crm.services.create_lead_update` | `crm.CreateLeadUpdateFunc` | Call-time read | Creates a lead update and returns its `ID` |
| `crm.services.update_lead_update` | `crm.UpdateLeadUpdateFunc` | Call-time read | Updates a lead update by ID and returns its `ID` |
| `crm.services.get_lead_update` | `crm.GetLeadUpdateFunc` | Call-time read | Loads a lead update by ID |
| `crm.services.search_lead_updates` | `crm.SearchLeadUpdatesFunc` | Call-time read | Searches lead updates by `lead_id`, `query`, and `limit` |
| `crm.services.delete_lead_update` | `crm.DeleteLeadUpdateFunc` | Call-time read | Deletes a lead update after human approval |
| `crm.services.create_lead_tag` | `crm.CreateLeadTagFunc` | Call-time read | Creates a lead tag and returns its `ID` |
| `crm.services.update_lead_tag` | `crm.UpdateLeadTagFunc` | Call-time read | Updates a lead tag by ID and returns its `ID` |
| `crm.services.get_lead_tag` | `crm.GetLeadTagFunc` | Call-time read | Loads a lead tag by ID |
| `crm.services.search_lead_tags` | `crm.SearchLeadTagsFunc` | Call-time read | Searches lead tags by `query` and `limit` |
| `crm.services.delete_lead_tag` | `crm.DeleteLeadTagFunc` | Call-time read | Deletes a lead tag after human approval |
| `users.current_user` | `func(context.Context) (int64, string, bool, bool)` | Call-time read | Optional fallback for `created_by_id` in `create_lead_update` / `update_lead_update` |

Timestamp formatting also resolves the user's timezone via `usersLib.Location(app, c.Context)` (from `lariv.users`), falling back to UTC if `nil`.

## Surface Area

### Lua Bindings (`lariv.*` in `script_env`)

All 18 bindings are contextual:

| Binding | Doc / Signature | Behavior |
| --- | --- | --- |
| `lariv.create_lead` | `create_lead({ transacting_party_id, source?, notes?, assigned_to_id?, order_expected_date?, tag_ids? }) -> int` | Requires positive `transacting_party_id`. Validates `source` and `YYYY-MM-DD` `order_expected_date`. Returns new lead ID. |
| `lariv.update_lead` | `update_lead({ id, transacting_party_id, source?, notes?, assigned_to_id?, order_expected_date?, tag_ids? }) -> int` | Requires positive `id` and `transacting_party_id`. Preserves existing tags if `tag_ids` is omitted (or non-slice). |
| `lariv.get_lead` | `get_lead({ id }) -> { id, transacting_party_id, status, source, notes, assigned_to_id, order_expected_date, tag_ids, updated_at }` | Formats `order_expected_date` as `YYYY-MM-DD` and `updated_at` as RFC3339 in user location. |
| `lariv.search_leads` | `search_leads({ query?, limit?, status? }) -> { results: [{ id, transacting_party_id, status, ... }] }` | Default `limit = 20`, capped at `50`. Row fields: `{ id, transacting_party_id, name, company, email, source, status }` (`status` lowercased). |
| `lariv.search_active_leads` | `search_active_leads({ query?, limit? }) -> { results: [...] }` | Same row shape as `search_leads` with fixed status `crm.LeadStatusActive` (`"active"`). |
| `lariv.search_converted_leads` | `search_converted_leads({ query?, limit? }) -> { results: [...] }` | Same row shape with fixed status `crm.LeadStatusConverted` (`"converted"`). |
| `lariv.search_failed_leads` | `search_failed_leads({ query?, limit? }) -> { results: [...] }` | Same row shape with fixed status `crm.LeadStatusFailed` (`"failed"`). |
| `lariv.convert_lead` | `convert_lead({ id }) -> int` | Returns converted-lead ID. |
| `lariv.fail_lead` | `fail_lead({ id, reason? }) -> int` | Passes optional string `reason` pointer; returns failed-lead ID. |
| `lariv.reactivate_lead` | `reactivate_lead({ id }) -> int` | Calls `crm.services.reactivate_lead` and returns `id`. |
| `lariv.create_lead_update` | `create_lead_update({ lead_id, description, datetime?, created_by_id? }) -> int` | Requires positive `lead_id`, non-blank `description`, and positive `created_by_id` (or `users.current_user`). |
| `lariv.update_lead_update` | `update_lead_update({ id, lead_id, description, datetime?, created_by_id? }) -> int` | Same field validation as `create_lead_update`, plus positive `id`. |
| `lariv.get_lead_update` | `get_lead_update({ id }) -> { id, lead_id, created_by_id, datetime, description }` | Formats `datetime` as RFC3339 in user location. |
| `lariv.search_lead_updates` | `search_lead_updates({ lead_id?, query?, limit? }) -> { results: [{ id, lead_id, created_by_id, datetime, description }] }` | Default `limit = 20`, capped at `50`. Optional `lead_id` filters updates. |
| `lariv.create_lead_tag` | `create_lead_tag({ name, color? }) -> int` | Passes raw `name` and `color` strings to service; returns new tag `ID`. |
| `lariv.update_lead_tag` | `update_lead_tag({ id, name, color? }) -> int` | Requires positive `id`; returns updated tag `ID`. |
| `lariv.get_lead_tag` | `get_lead_tag({ id }) -> { id, name, color }` | Requires positive `id`. |
| `lariv.search_lead_tags` | `search_lead_tags({ query?, limit? }) -> { results: [{ id, name, color }] }` | Default `limit = 20`, capped at `50`. |

Valid `source` values for leads: `"web_form"`, `"cold_outreach"`, `"scrape_list"`, `"referral"`, `"other"` (`crm.LeadSource*`).

### HITL Bindings (`script_env`)

| Binding | Doc / Signature | Behavior |
| --- | --- | --- |
| `delete_lead` | `delete_lead({ id }) -> { deleted, id }  // requires human approval. Converted and failed leads cannot be deleted.` | Calls `crm.services.delete_lead` and returns `{ deleted: true, id }`. |
| `delete_lead_update` | `delete_lead_update({ id }) -> { deleted, id }  // requires human approval` | Calls `crm.services.delete_lead_update` and returns `{ deleted: true, id }`. |
| `delete_lead_tag` | `delete_lead_tag({ id }) -> { deleted, id }  // requires human approval. Removes the tag from leads.` | Calls `crm.services.delete_lead_tag` and returns `{ deleted: true, id }`. |

### Error Handling

- `Install(nil)` returns `"app is nil"`.
- Missing or non-map arguments return `"<name> requires an object argument"`.
- Invalid IDs return `"<name> requires a positive <noun> id"` (`"lead"`, `"lead update"`, or `"lead tag"`).
- Lead write validation errors: `"transacting_party_id must be a positive integer"`, `"invalid source %q"`, `"order_expected_date must be YYYY-MM-DD"`.
- Lead update write validation errors: `"lead_id must be a positive integer"`, `"description is required"`, `"datetime must be RFC3339 or YYYY-MM-DDTHH:MM"`, `"created_by_id is required outside an authenticated session"`.
- Missing domain services return `"<bus_key> not available"`.

### Exported Go API (`plugins/crm_script_env/lib`)

- **Lifecycle**: `GetPlugin`, `RegisterPhaseMeta`, `RegisterPhase` (`Begin`, `End`).
- **Setup**: `Install(app *core.App) error`.

## Examples

The snippet below has a verified, runnable counterpart in [lib/example_test.go](./lib/example_test.go).

```go
app := &core.App{}
_ = scriptenv.Install(app)

app.SetItem(crm.CreateLeadFunc(func(_ context.Context, input crm.LeadWrite) (int64, error) {
	return 42, nil
}), "crm", "services", "create_lead")
app.SetItem(crm.SearchLeadsFunc(func(_ context.Context, query, status string, limit int) ([]crm.LeadListRow, error) {
	return []crm.LeadListRow{
		{LeadID: 42, TransactingPartyID: 7, Name: "Acme", Status: "Active", Source: "referral"},
	}, nil
}), "crm", "services", "search_leads")
app.SetItem(crm.CreateLeadUpdateFunc(func(_ context.Context, input crm.LeadUpdateWrite) (crm.LeadUpdate, error) {
	return crm.LeadUpdate{ID: 5, LeadID: input.LeadID, CreatedByID: input.CreatedByID, Datetime: time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC), Description: input.Description}, nil
}), "crm", "services", "create_lead_update")
app.SetItem(crm.DeleteLeadFunc(func(_ context.Context, id int64) error {
	return nil
}), "crm", "services", "delete_lead")
app.SetItem(func(context.Context) (int64, string, bool, bool) {
	return 3, "alice", true, true
}, "users", "current_user")

_ = crmenv.Install(app)

reg, _ := app.GetItem[*scriptenv.Registry]("script_env", "registry")
res, err := scriptenv.Run(
	scriptenv.Ctx{Context: context.Background(), App: app},
	reg,
	`local id = lariv.create_lead({ transacting_party_id = 7, source = "referral" })
	 local s = lariv.search_active_leads({ query = "Acme" })
	 local uid = lariv.create_lead_update({ lead_id = id, description = "Called", datetime = "2026-12-01T09:00:00Z" })
	 return id .. ":" .. s.results[1].status .. ":" .. uid`,
	scriptenv.DefaultLimits,
)
fmt.Println("crm:", res, "err:", err)

for _, b := range scriptenv.ListHITLBindings(app) {
	if b.Name == "delete_lead" {
		out, err := b.Run(context.Background(), app, nil, []any{map[string]any{"id": int64(42)}})
		fmt.Println("hitl:", out, "err:", err)
	}
}
```

Output:

```text
crm: 42:active:5 err: <nil>
hitl: map[deleted:true id:42] err: <nil>
```

## Key Design Decisions

- **Late service lookup & optional registrars**: Domain services are resolved per call from `c.App` (or `app` for HITL), and missing `script_env` registrars are silently skipped in `Install`. Note that `get_lead`, `get_lead_update`, and `search_lead_updates` pass the `app` captured by `Install` (rather than `c.App`) to `usersLib.Location`.
- **Flexible `datetime` parsing for lead updates**: `parseLeadUpdateWrite` accepts `time.RFC3339`, `"2006-01-02T15:04:05"`, or `"2006-01-02T15:04"`, converting the result to UTC and defaulting to `time.Now().UTC()` when omitted or blank.
- **Authenticated user fallback**: When `created_by_id` is absent or non-positive, `parseLeadUpdateWrite` reads `users.current_user` from `c.App`.
- **`tag_ids` replacement semantics**: `parseInt64Slice` only matches `[]any` (filtering positive integers). Passing a non-slice value (including an empty Lua table `{}` decoded as `map[string]any{}`) leaves `hasTags == false`, so `update_lead` preserves existing tags rather than clearing them (contrast with `lariv.documents_script_env`).
- **Permissive search args & status casing**: `parseSearchArgs` ignores missing/non-object arguments and caps `limit` at `50`. `search_leads` lowercases `status` in result rows, while `get_lead` returns `r.Status` as-is.
- **Non-destructive `End`**: `RegisterPhase.End` is a no-op.
