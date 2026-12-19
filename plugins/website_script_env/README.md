# `lariv.website_script_env`

`lariv.website_script_env` (`v0.0.1`, fingerprint `b1e41a9c-bf39-4ebf-8f3f-29187ef87e45`) registers website route create, update, get, and search bindings in `lariv.script_env` and the human-in-the-loop (HITL) `delete_website_route` binding in `lariv.script_env`.

## Lifecycle & Dependencies

```mermaid
flowchart TD
    HT["lariv.html_template"]
    W["lariv.website (provide, register)"]
    SE["lariv.script_env (register)"]

    R["Register: lariv.website_script_env.register (Install)"]

    W --> R
    SE --> R
    HT -.->|"plugin dep"| R

    R --> S1["script_env: create_website_route, update_website_route,<br/>get_website_route, search_website_routes"]
    R --> H1["script_env HITL: delete_website_route"]
```

- **Plugin dependencies**: `lariv.html_template` (`69594f49-91ea-45f2-8a28-a11051d81810`), `lariv.website` (`e4cf284a-e717-4ae0-8f84-6eff367b317d`), `lariv.script_env` (`78e58945-58c0-41e5-936b-2f3415654750`).
- **Phase dependencies** (`lariv.website_script_env.register`, fingerprint `ba185194-df2e-43c6-8877-7a0fa5bf2d0b`): `websitelib.ProvideWebsitePhaseMeta`, `websitelib.RegisterPhaseMeta`, and `scriptenvlib.RegisterPhaseMeta`.
- There is no `Provide` or `Run` phase.

## Bus Keys

The plugin publishes no bus keys of its own. All keys below are read from `core.App`:

| Bus Key | Go Type | Stage | Purpose |
| --- | --- | --- | --- |
| `script_env.services.register_contextual` | `scriptenv.RegisterContextualFunc` | Register (read) | Registers the 4 website route script bindings (skipped if absent or nil) |
| `script_env.services.register_hitl` | `scriptenv.RegisterHITLFunc` | Register (read) | Registers `delete_website_route` (skipped if absent or nil) |
| `website.services.create_route` | `websitelib.CreateRouteFunc` | Call-time read | Creates a website route and returns its ID |
| `website.services.update_route` | `websitelib.UpdateRouteFunc` | Call-time read | Updates an existing website route |
| `website.services.get_route` | `websitelib.GetRouteFunc` | Call-time read | Loads a website route by ID |
| `website.services.search_routes` | `websitelib.SearchRoutesFunc` | Call-time read | Searches website routes by query and limit |
| `website.services.delete_route` | `websitelib.DeleteRouteFunc` | Call-time read | Deletes a route URL mapping after human approval |

## Surface Area

### Lua Bindings (`lariv.*` in `script_env`)

All four bindings are contextual:

| Binding | Doc / Signature | Behavior |
| --- | --- | --- |
| `lariv.create_website_route` | `create_website_route({ path, page_id, is_active?, theme?, reference_ids? }) -> int` | Requires positive `page_id`. `path` and `theme` default to `""` when omitted or non-string; `is_active` is optional `bool`; `reference_ids` is optional positive-int array (`[]any` or `[]int64`). Returns the new route ID. |
| `lariv.update_website_route` | `update_website_route({ id, path?, page_id?, is_active?, theme?, reference_ids? }) -> int` | Requires positive `id`. Optional fields are populated only when present and non-nil, and are type-checked (`string`, positive int, `bool`, positive-int array). |
| `lariv.get_website_route` | `get_website_route({ id }) -> { id, path, page_id, is_active, theme, reference_ids }` | Requires positive `id`. Returns the route details map. |
| `lariv.search_website_routes` | `search_website_routes({ query, limit? }) -> { results: [{ id, path, page_id, is_active, theme }] }` | Requires non-blank `query` (after `strings.TrimSpace`). Default `limit = 20`; explicit non-nil `limit` must be a positive integer. |

### HITL Binding (`script_env`)

| Binding | Doc / Signature | Behavior |
| --- | --- | --- |
| `delete_website_route` | `delete_website_route({ id }) -> { deleted, id }  // remove a website route URL mapping without deleting the page VNode` | Requires positive `id`. Calls `website.services.delete_route` and returns `{ deleted: true, id }`. |

### Error Handling

- `Install(nil)` returns `"app is nil"`.
- All bindings return `"<name> requires an object argument"` when `args` is empty, `args[0]` is `nil`, or `args[0]` is not `map[string]any`.
- Missing domain services return `"<bus_key> not available"` (checked right after `requireObjectArg`, before field validation).
- Field errors: `"create_website_route requires a positive page_id"`, `"update_website_route requires a positive route id"`, `"update_website_route requires a positive page_id"`, `"get_website_route requires a positive route id"`, `"delete_website_route requires a positive route id"`, `"search_website_routes requires query"`, `"limit must be a positive integer"`, `"path must be a string"`, `"theme must be a string"`, `"is_active must be a boolean"`, `"reference_ids must be an array of positive integers"`, `"reference_ids must contain positive integers"`.

### Exported Go API (`plugins/website_script_env/lib`)

- **Lifecycle**: `GetPlugin`, `RegisterPhaseMeta`, `RegisterPhase` (`Begin`, `End`).
- **Setup**: `Install(app *core.App) error`.

## Examples

The snippet below has a verified, runnable counterpart in [lib/example_test.go](./lib/example_test.go).

```go
app := &core.App{}
_ = scriptenv.Install(app)

app.SetItem(websitelib.CreateRouteFunc(func(_ context.Context, in websitelib.CreateRouteInput) (int64, error) {
	fmt.Println("created:", in.Path, "page:", in.PageID)
	return 42, nil
}), "website", "services", "create_route")
app.SetItem(websitelib.GetRouteFunc(func(_ context.Context, id int64) (websitelib.RouteInfo, error) {
	return websitelib.RouteInfo{ID: id, Path: "/about", PageID: 7, IsActive: true, Theme: "default"}, nil
}), "website", "services", "get_route")
app.SetItem(websitelib.DeleteRouteFunc(func(_ context.Context, id int64) error {
	fmt.Println("deleted route:", id)
	return nil
}), "website", "services", "delete_route")

_ = websiteenv.Install(app)

reg, _ := app.GetItem[*scriptenv.Registry]("script_env", "registry")
res, err := scriptenv.Run(
	scriptenv.Ctx{Context: context.Background(), App: app},
	reg,
	`local id = lariv.create_website_route({ path = "/about", page_id = 7 })
	 local r = lariv.get_website_route({ id = id })
	 return r.path .. ":" .. tostring(r.is_active)`,
	scriptenv.DefaultLimits,
)
fmt.Println("route:", res, "err:", err)

for _, b := range scriptenv.ListHITLBindings(app) {
	if b.Name == "delete_website_route" {
		out, err := b.Run(context.Background(), app, nil, []any{map[string]any{"id": int64(42)}})
		fmt.Println("hitl:", out, "err:", err)
	}
}
```

Output:

```text
created: /about page: 7
route: /about:true err: <nil>
deleted route: 42
hitl: map[deleted:true id:42] err: <nil>
```

## Key Design Decisions

- **Late service lookup & optional registrars**: Domain services are resolved on each call, and missing `script_env` registrars are silently skipped in `Install`.
- **Service-first check order**: Unlike the finance adapters, bindings check `website.services.*` availability right after `requireObjectArg` and before field validation.
- **Stricter `search_website_routes` validation**: Requires a non-blank `query` and rejects non-integer or non-positive explicit `limit` values (whereas `search_invoices` and `search_purchases` ignore invalid `limit` values).
- **Direct Lua write bindings vs. HITL delete**: Route creation and updates are exposed directly as Lua bindings in `script_env`, while deleting a route URL mapping requires HITL approval and leaves the underlying page VNode intact.
- **Dual slice support in `parseIDSlice` & `asInt64` truncation**: `parseIDSlice` accepts both `[]any` (from Lua) and `[]int64` (from Go callers), rejecting non-positive entries. Note that in `update_website_route`, `reference_ids` is copied into a pointer to the slice only when present and non-nil; passing `[]int64` skips element positivity checks that `[]any` performs. `asInt64` accepts `int64`, `int`, and `float64` (truncating fractional values).
- **Non-destructive `End`**: `RegisterPhase.End` is a no-op.
