# `lariv.documents`

`lariv.documents` (`v0.0.1`, fingerprint `ab608158-26ad-4680-9dbb-5bccc047e373`) manages documents, document templates, tags, revision history (with 5-minute autosave coalescing and optimistic concurrency), Unix-style per-item access control, sandboxed Lua data scripts compiled with Markdown Go templates into sanitized HTML, extension hooks, typed bus services, embedded web components, HTML fragments, and HTTP routes.

## Lifecycle & Dependencies

```mermaid
flowchart TD
    subgraph External["External Plugin Phases"]
        PG["lariv.pgdb<br/>(provide_pgdb, register_config)"]
        MG["lariv.migration<br/>(provide_migrations)"]
        HS["lariv.http_server<br/>(provide_routes, provide_html_frags)"]
        WC["lariv.web_components<br/>(provide, register_route)"]
        US["lariv.users<br/>(register)"]
        DB["lariv.dashboard<br/>(provide_apps, register)"]
        CM["lariv.codemirror<br/>(provide, register)"]
        MD["lariv.milkdown<br/>(register_route, register_component)"]
    end

    subgraph P["Provide"]
        DP["lariv.documents.provide<br/>(seed lua/template/addon hook maps)"]
    end

    subgraph R["Register"]
        DR["lariv.documents.register<br/>(Install)"]
        DC["seed config.documents (if absent)"]
        DM["installModels (5 pgdb.Models)"]
        DS["installServices (19 bus funcs)"]
        DMI["installMigration (11 migrations)"]
        DWC["register 7 web components"]
        DF["installFragments (3 html_frags)"]
        DRO["installRoutes (50 base + 52 variants)"]
        DT["installAppTile (dashboard.apps)"]
    end

    DP --> DR
    PG --> DR
    MG --> DR
    HS --> DR
    WC --> DR
    US --> DR
    DB --> DR
    CM --> DR
    MD --> DR
    DR --> DC --> DM --> DS --> DMI --> DWC --> DF --> DRO --> DT
```

Phase metadata exported from `plugins/documents/lib`:

| Phase Meta | Phase Name | Stage | Fingerprint |
| --- | --- | --- | --- |
| `ProvidePhaseMeta` | `lariv.documents.provide` | Provide | `8b2a9b42-d24e-4b64-bf40-8c956a9f8f56` |
| `RegisterPhaseMeta` | `lariv.documents.register` | Register | `3ff71f1f-cdf7-400d-af2e-26a89a260340` |

Plugin dependencies (`GetPlugin().Dependencies`):

| Plugin Name | Fingerprint |
| --- | --- |
| `lariv.html_template` | `69594f49-91ea-45f2-8a28-a11051d81810` |
| `lariv.pgdb` | `cd31135f-df64-4153-bdba-e6b7046de967` |
| `lariv.migration` | `4cbeb23e-f98f-4e8c-9452-d5fdb8062881` |
| `lariv.http_server` | `13d02b15-5b90-45f4-9530-8531cd408486` |
| `lariv.web_components` | `d9e07f18-cbd7-4018-88a7-45b66b7ff49c` |
| `lariv.users` | `7edd2810-b778-4441-84b1-d25c3b25ea47` |
| `lariv.dashboard` | `cd33d91e-9170-4796-9cd0-7f71a9b6dd3e` |
| `lariv.codemirror` | `d6047760-0819-4294-b095-78bca2edfd61` |
| `lariv.milkdown` | `c63aabad-1581-46fa-8e4e-c484b49c9bf1` |
| `lariv.markdown` | `478366aa-2a57-4073-9c73-2251e6ed8be9` |

`RegisterPhaseMeta` declares 15 phase dependencies: `ProvidePhaseMeta`, `pgdblib.ProvidePgDBPhaseMeta`, `pgdblib.RegisterPgDBConfigPhaseMeta`, `migrationlib.ProvideMigrationPhaseMeta`, `httpserverlib.ProvideRoutesPhaseMeta`, `httpserverlib.ProvideHTMLFragsPhaseMeta`, `webcomponentslib.ProvideWebComponentsPhaseMeta`, `webcomponentslib.RegisterWebComponentsRoutePhaseMeta`, `userslib.RegisterPhaseMeta`, `dashboardlib.ProvideAppsPhaseMeta`, `dashboardlib.RegisterPhaseMeta`, `larivcodemirrorlib.ProvideCodemirrorPhaseMeta`, `larivcodemirrorlib.RegisterCodemirrorPhaseMeta`, `larivmilkdownlib.RegisterMilkdownRoutePhaseMeta`, and `larivmilkdownlib.RegisterMilkdownComponentPhaseMeta`.

## Bus Keys

| Key Path | Go Type | Access | Stage / Purpose |
| --- | --- | --- | --- |
| `db.pg` | `*pgxpool.Pool` | Read | Runtime queries/migrations (from `lariv.pgdb`) |
| `config.documents` | `*Config` | Read / Write | Lua compile cache TTL/size; `Install` seeds defaults if absent |
| `migrations` | `*migration.Registry` | Read | Registers 11 migrations under `"documents"` |
| `routes` | `*map[string]core.AppGetter[http_server.Route]` | Read / Write | Mounted via `httplib.Mount` |
| `route_keys.documents.*` | `string` | Write | Reverse-lookup keys recorded by `httplib.Mount` |
| `route_keys.users.select` | `string` | Read | Resolved via `httplib.Path(app, "users", "select")` for owner picker |
| `html_frags` | `*map[string]http_server.HTMLFrag` | Write | Registers `lariv.documents.{document,nav,body}` |
| `web_components` | web component registry | Write | Registers 7 `lariv-document-*` custom elements |
| `users.guards.auth` | `func(*core.App, http.Handler) http.Handler` | Read | Wraps every mounted route |
| `users.current_user` | `func(context.Context) (int64, string, bool, bool)` | Read | Resolves `users.Actor` per request |
| `dashboard.apps.lariv.documents` | `dashboard.AppTile` | Write | Dashboard launcher tile (`RoleAdmin`, icon `file-text`) |
| `documents.default_html_template` | `string` | Read / Write | Optional override via `SetDefaultHTMLTemplate` / `DefaultHTMLTemplateForApp` |
| `documents.lua_env_patches` | `*map[string]any` (`LuaEnvPatchFunc`) | Write / Read | Seeded in Provide; applied in lexical key order |
| `documents.lua_tooltip_patches` | `*map[string]any` (`LuaTooltipPatchFunc`) | Write / Read | Seeded in Provide; applied in lexical key order |
| `documents.text_template_patches` | `*map[string]any` (`TextTemplatePatchFunc`) | Write / Read | Seeded in Provide; applied in lexical key order |
| `documents.html_template_patches` | `*map[string]any` (`HTMLTemplatePatchFunc`) | Write / Read | Seeded in Provide; applied in lexical key order |
| `documents.detail_addons` | `*map[string]any` (internal `detailAddonEntry`) | Write / Read | Seeded in Provide; sorted by `order` then `key` |
| `documents.template_detail_addons` | `*map[string]any` (internal `detailAddonEntry`) | Write / Read | Seeded in Provide; sorted by `order` then `key` |
| `documents.template_defaults_patches` | `*map[string]any` (internal `templateDefaultsPatchEntry`) | Write / Read | Seeded in Provide; applied in lexical key order |
| `models.documents.document` | `*pgdb.Model` | Write / Read | `documents.documents` (default search: `document_number`) |
| `models.documents.document_tag` | `*pgdb.Model` | Write / Read | `documents.document_tags` (default search: `name`) |
| `models.documents.document_template` | `*pgdb.Model` | Write / Read | `documents.document_templates` (default search: `name`) |
| `models.documents.preferences` | `*pgdb.Model` | Write / Read | `documents.document_preferences` (default search: `default_template_id`) |
| `models.documents.document_revision` | `*pgdb.Model` | Write / Read | `documents.document_revisions` (default search: `document_number`) |
| `documents.services.*` | 19 typed func types | Write | See [Services](#services-documentsservices) below |

## Surface Area

### Configuration (`[documents]`)

| Field | TOML / JSON Key | Default | Notes |
| --- | --- | --- | --- |
| `Config.LuaCacheTTL` | `luaCacheTTL` | `"10m"` | Parsed with `time.ParseDuration`; missing, invalid, or non-positive values silently fall back to `10m`. |
| `Config.LuaCacheMaxEntries` | `luaCacheMaxEntries` | `128` | LRU eviction cap on compiled Lua scripts; non-positive values silently fall back to `128`. |

`lariv.documents` does not register a config phase with `lariv.config`; it reads `config.documents` if populated and seeds defaults in `Install` when absent.

### HTTP Routes (`routeOwner = "documents"`)

All 50 base routes are wrapped with `users.guards.auth` and require a valid `users.current_user` (returns HTTP 401 `"unauthenticated"` otherwise). Routes marked **partial** (29 total: 23 `GET`, 6 `QUERY`) also mount `<name>_partial` (under `/partials/...`, for `GET`/`QUERY`) and `<name>_nav` (under `/nav/...`, for `GET`), for **102 mounted handlers** total.

| Method | Path | Name | Partial | Access Check |
| --- | --- | --- | --- | --- |
| `GET` / `QUERY` | `/dashboard/documents` | `list` / `list_query` | Yes | Filtered by `RightRead` |
| `GET` / `QUERY` | `/dashboard/documents/select` | `select` / `select_query` | Yes | Filtered by `RightRead` |
| `GET` / `POST` | `/dashboard/documents/create` | `create` / `create_submit` | GET | `RightExecute` on selected template; `grantNew` on created doc |
| `GET` / `POST` | `/dashboard/documents/preferences` | `preferences_get` / `preferences_post` | GET | `roleAllowed` (Admin or Superuser) |
| `GET` / `POST` | `/dashboard/documents/preferences/access` | `defaults_get` / `defaults_post` | GET | `roleAllowed`; `apply_all` additionally requires `Superuser` |
| `GET` | `/dashboard/documents/template-defaults` | `template_defaults` | No | `RightExecute` on `template_id` (JSON) |
| `POST` | `/dashboard/documents/preview` | `preview` | No | `RightExecute` on `template_id` |
| `GET` / `POST` | `/dashboard/documents/{id}` | `detail` / `detail_submit` | GET | `RightRead` / `RightWrite` (+ `RightExecute` if changing template) |
| `POST` | `/dashboard/documents/{id}/autosave` | `autosave` | No | `RightWrite` (+ `RightExecute` if changing template); JSON |
| `GET` | `/dashboard/documents/{id}/history` | `history` | Yes | `RightRead` |
| `POST` | `/dashboard/documents/{id}/history/prune` | `history_prune` | No | `RightWrite` |
| `GET` | `/dashboard/documents/{id}/history/{revId}` | `history_detail` | Yes | `RightRead` |
| `POST` | `/dashboard/documents/{id}/history/{revId}/restore` | `history_restore` | No | `RightWrite` |
| `GET` / `POST` | `/dashboard/documents/{id}/delete` | `delete` / `delete_submit` | GET | `RightWrite` |
| `POST` | `/dashboard/documents/{id}/duplicate` | `duplicate` | No | `RightRead` on source; `grantNew` on copy |
| `GET` | `/dashboard/documents/{id}/export/html` | `export_html` | No | `RightRead`; `?inline=1` omits `Content-Disposition: attachment`; `?standalone=1` inlines all subresources as a single offline HTML file |
| `GET` / `POST` | `/dashboard/documents/{id}/permissions` | `permissions` / `permissions_submit` | GET | `AuthorizeSetAccess` (owner or superuser) |
| `GET` / `QUERY` | `/dashboard/document-tags` | `tags_list` / `tags_list_query` | Yes | Auth guard only |
| `GET` / `POST` | `/dashboard/document-tags/create` | `tags_create` / `tags_create_submit` | GET | Auth guard only |
| `GET` / `QUERY` | `/dashboard/document-tags/select` | `tags_select` / `tags_select_query` | Yes | Auth guard only |
| `GET` | `/dashboard/document-tags/{id}` | `tags_detail` | Yes | Auth guard only (documents list filtered by `RightRead`) |
| `GET` / `POST` | `/dashboard/document-tags/{id}/edit` | `tags_edit` / `tags_edit_submit` | GET | Auth guard only |
| `GET` / `POST` | `/dashboard/document-tags/{id}/delete` | `tags_delete` / `tags_delete_submit` | GET | Auth guard only |
| `GET` / `QUERY` | `/dashboard/document-templates` | `templates_list` / `templates_list_query` | Yes | Filtered by `RightRead` |
| `GET` / `POST` | `/dashboard/document-templates/create` | `templates_create` / `templates_create_submit` | GET | `grantNew` on created template |
| `GET` / `QUERY` | `/dashboard/document-templates/select` | `templates_select` / `templates_select_query` | Yes | Filtered by `RightExecute` |
| `GET` | `/dashboard/document-templates/{id}` | `templates_detail` | Yes | `RightRead` |
| `GET` / `POST` | `/dashboard/document-templates/{id}/edit` | `templates_edit` / `templates_edit_submit` | GET | `RightWrite` |
| `GET` / `POST` | `/dashboard/document-templates/{id}/delete` | `templates_delete` / `templates_delete_submit` | GET | `RightWrite` |
| `POST` | `/dashboard/document-templates/{id}/duplicate` | `templates_duplicate` | No | `RightRead` on source; `grantNew` on copy |
| `GET` / `POST` | `/dashboard/document-templates/{id}/permissions` | `templates_permissions` / `templates_permissions_submit` | GET | `AuthorizeSetAccess` (owner or superuser) |

### Models & Migrations

Schema migrations registered under `"documents"`:

| Version | Name | Summary |
| --- | --- | --- |
| 1 | `create_documents` | Enables `pg_trgm`; creates `documents` (with GIN trigram index on `document_number`) and `document_preferences`. |
| 2 | `add_document_number_format` | Adds `document_preferences.document_number_format` and `document_number_seq`. |
| 3 | `add_issued_date` | Adds `documents.issued_date date`. |
| 4 | `add_document_revisions` | Creates `document_revisions` (`ON DELETE CASCADE`) with `(document_id, created_at DESC, id DESC)` index. |
| 5 | `add_lua_script` | Adds `lua_script` to `documents` and `document_revisions`. |
| 6 | `add_document_tags` | Creates `document_tags` (default color `6514417` / `#6366f1`) and `document_tag_links`. |
| 7 | `add_revision_number` | Adds `revision_number` to `documents` and `document_revisions`. |
| 8 | `add_document_templates` | Creates `document_templates`, `document_template_tag_links`, `documents.template_id`, `document_preferences.default_template_id`; migrates row `id = 1` preferences into a `'Default'` template and drops legacy columns. |
| 9 | `add_document_name` | Adds `name` to `documents` and `document_revisions`, plus GIN trigram index `documents_name_trgm`. |
| 10 | `add_permissions` | Adds `owner_id`, `role`, `permissions` (default `7` = owner-only) to `documents` and `document_templates`; adds `default_document_permissions` and `default_template_permissions` (default `15` = `DefaultNew()`) to `document_preferences`; backfills `documents.owner_id` from the earliest `'create'` revision when the user exists. |
| 11 | `add_template_defaults` | Adds `default_content` and `default_lua_script` to `document_templates`. |

Go structs: `Document`, `DocumentRevision`, `DocumentTag`, `DocumentTemplate`, `Preferences`, `DefaultAccess`.

### Permissions & Access Control (`permissions.go`)

`Permissions` (`int32`) uses a Unix-style 12-bit layout matching the legacy Rust `NodePermissions` format:

- Owner (`UserRead`, `UserWrite`, `UserExecute`: bits 0–2)
- Role (`RoleRead`, `RoleWrite`, `RoleExecute`: bits 3–5)
- Other (`OtherRead`, `OtherWrite`, `OtherExec`: bits 6–8)
- All (`AllRead`, `AllWrite`, `AllExecute`: bits 9–11) — applies to every actor

Rights: `RightRead`, `RightWrite`, `RightExecute`. Presets: `ForOwner()` (`7`), `DefaultNew()` (`15`, owner rwx + role r--), `Legacy()` (`511` / `0777`, User/Role/Other rwx with `All*` unset).

Helpers: `Access{OwnerID, Role, Permissions}`, `(*Permissions).Allows`, `Has`, `Describe` (returns `AccessSummary`), `Summary`, `(*Access).Allows`, `AuthorizeView`, `AuthorizeChange`, `AuthorizeUse`, `AuthorizeSetAccess`, and sentinel `ErrForbidden`.

### Web Components & HTML Fragments

Embedded custom elements registered via `lariv.web_components`:

- `lariv-document-print-button`
- `lariv-document-dirty-form`
- `lariv-document-preview-tab`
- `lariv-document-editor-layout`
- `lariv-document-template-sync`
- `lariv-document-info-tooltip`
- `lariv-document-content-editor`

HTML fragments registered in `lariv.http_server` (from package `plugins/documents/lib/fragments`):

- `FragDocument` (`"lariv.documents.document"`) — `Shell`
- `FragNav` (`"lariv.documents.nav"`) — `Nav`
- `FragBody` (`"lariv.documents.body"`) — `Body`

### Services (`documents.services.*`)

Typed input structs: `DocumentWrite`, `DocumentTemplateWrite`.

| Bus Key | Type | Notes |
| --- | --- | --- |
| `create_document` | `CreateDocumentFunc` | Auto-allocates `DocumentNumber` if blank; assigns `Legacy()` access |
| `update_document` | `UpdateDocumentFunc` | Requires `DocumentNumber`; writes `RevisionSourceManual` |
| `get_document` | `GetDocumentFunc` | Loads document and populates `TagIDs` |
| `search_documents` | `SearchDocumentsFunc` | Defaults `limit <= 0` to `20`; populates `TagIDs` |
| `delete_document` | `DeleteDocumentFunc` | Returns `NotFoundError` if missing |
| `create_document_tag` | `CreateDocumentTagFunc` | Validates name & 6-digit hex color (default `#6366f1`) |
| `update_document_tag` | `UpdateDocumentTagFunc` | Validates name & hex color |
| `get_document_tag` | `GetDocumentTagFunc` | Returns `NotFoundError` if missing |
| `search_document_tags` | `SearchDocumentTagsFunc` | Defaults `limit <= 0` to `20` |
| `delete_document_tag` | `DeleteDocumentTagFunc` | Returns `NotFoundError` if missing |
| `list_document_revisions` | `ListDocumentRevisionsFunc` | Paginated (`limit < 1` → `20`), newest first |
| `get_document_revision` | `GetDocumentRevisionFunc` | Returns `NotFoundError` if missing |
| `restore_document_revision` | `RestoreDocumentRevisionFunc` | Updates doc and appends `RevisionSourceRestore` |
| `prune_autosave_revisions` | `PruneAutosaveRevisionsFunc` | Deletes rows with `source = 'autosave'` |
| `create_document_template` | `CreateDocumentTemplateFunc` | Assigns `Legacy()` access |
| `update_document_template` | `UpdateDocumentTemplateFunc` | Syncs tags when `ReplaceTags` is true |
| `get_document_template` | `GetDocumentTemplateFunc` | Loads template and `TagIDs` |
| `search_document_templates` | `SearchDocumentTemplatesFunc` | Defaults `limit <= 0` to `20` |
| `delete_document_template` | `DeleteDocumentTemplateFunc` | Returns `NotFoundError` if missing |

### Extension Hooks, Rendering & Helpers

- Lifecycle: `GetPlugin`, `Install`, `ProvidePhase`, `RegisterPhase`, `ProvidePhaseMeta`, `RegisterPhaseMeta`.
- Extension registration: `RegisterLuaEnvPatch` (`LuaEnvPatchFunc`), `RegisterLuaTooltipPatch` (`LuaTooltipPatchFunc`), `BuildLuaTooltip`, `DefaultLuaTooltip`, `RegisterTextTemplatePatch` (`TextTemplatePatchFunc`), `RegisterHTMLTemplatePatch` (`HTMLTemplatePatchFunc`), `RegisterDetailAddon` (`DetailAddonFunc`), `RegisterTemplateDetailAddon` (`DetailAddonFunc`), `RegisterTemplateDefaultsPatch` (`TemplateDefaultsPatchFunc`).
- HTML export & defaults: `RenderDocumentHTML`, `BundleStandaloneHTML`, `TemplateData`, `DefaultHTMLTemplate`, `SetDefaultHTMLTemplate`, `DefaultHTMLTemplateForApp`, `BusNamespace` (`"documents"`).
- Misc & errors: `FormatTagColor`, `RevisionSourceCreate` / `RevisionSourceManual` / `RevisionSourceAutosave` / `RevisionSourceRestore`, `ValidationError` (422), `NotFoundError` (404), `ConflictError` (409), `ErrForbidden` (403).

## Examples

All snippets below have verified, runnable counterparts in [lib/example_test.go](./lib/example_test.go) (no Postgres required).

### 1. Checking exclusive-class permissions

```go
ownerID := int64(42)
role := "editors"
access := docslib.Access{
	OwnerID:     &ownerID,
	Role:        &role,
	Permissions: docslib.DefaultNew(), // owner rwx, role r--
}

owner := userslib.Actor{UserID: 42, Role: "editors"}
peer := userslib.Actor{UserID: 7, Role: "editors"}
other := userslib.Actor{UserID: 99, Role: "viewers"}
super := userslib.Actor{UserID: 1, Superuser: true}

fmt.Println("summary:", access.Permissions.Summary())
fmt.Println("owner write:", access.Allows(docslib.RightWrite, owner))
fmt.Println("peer read:", access.Allows(docslib.RightRead, peer))
fmt.Println("peer write:", access.Allows(docslib.RightWrite, peer))
fmt.Println("other read:", access.Allows(docslib.RightRead, other))
fmt.Println("superuser write:", access.Allows(docslib.RightWrite, super))
```

Output:

```text
summary: user rwx | role r-- | other --- | all ---
owner write: true
peer read: true
peer write: false
other read: false
superuser write: true
```

### 2. Formatting a tag color

```go
fmt.Println(docslib.FormatTagColor(0x006366f1))
fmt.Println(docslib.FormatTagColor(0x0000ff00))
```

Output:

```text
#6366f1
#00ff00
```

### 3. Rendering Lua + Markdown + HTML export

```go
issued := time.Date(2026, 4, 15, 0, 0, 0, 0, time.UTC)
doc := docslib.Document{
	DocumentNumber: "INV-26-27-1",
	Name:           "Quarterly Report",
	RevisionNumber: "2",
	IssuedDate:     &issued,
	LuaScript:      `return { client = "Acme", total = 1500 }`,
	Content:        "Prepared for **{{.client}}**: ${{.total}}.",
}
tmpl := `<article><h1>{{.Name}} ({{.DocumentNumber}}, Rev {{.RevisionNumber}})</h1><time>{{.IssuedDate}}</time>{{.Content}}</article>`

html, err := docslib.RenderDocumentHTML(context.Background(), &core.App{}, doc, tmpl)
fmt.Println("err:", err)
fmt.Println(strings.TrimSpace(html))
```

Output:

```text
err: <nil>
<article><h1>Quarterly Report (INV-26-27-1, Rev 2)</h1><time>2026-04-15</time><p>Prepared for <strong>Acme</strong>: $1500.</p>
</article>
```

### 4. Patching the Lua Script tooltip

```go
app := &core.App{}
_ = docslib.RegisterLuaTooltipPatch(app, "20_second", func(_ context.Context, _ *core.App, current string) string {
	return current + "\nExtra: company"
})
_ = docslib.RegisterLuaTooltipPatch(app, "10_first", func(_ context.Context, _ *core.App, current string) string {
	return current + "\nExtra: invoice"
})

tip := docslib.BuildLuaTooltip(context.Background(), app)
lines := strings.Split(tip, "\n")
fmt.Println(lines[len(lines)-2])
fmt.Println(lines[len(lines)-1])
```

Output:

```text
Extra: invoice
Extra: company
```

### 5. Overriding the default HTML template

```go
app := &core.App{}
fmt.Println("before matches builtin:", docslib.DefaultHTMLTemplateForApp(app) == docslib.DefaultHTMLTemplate)

docslib.SetDefaultHTMLTemplate(app, `<main>{{.Content}}</main>`)
fmt.Println("after:", docslib.DefaultHTMLTemplateForApp(app))
```

Output:

```text
before matches builtin: true
after: <main>{{.Content}}</main>
```

## Key Design Decisions

- **Exclusive-class access control (Go & SQL parity)**: Superusers always pass and `All*` bits apply to everyone; otherwise exactly one class applies — owner (`User*`), matching role (`Role*`), or everyone else (`Other*`). `accessPredicate` mirrors `Permissions.Allows` in SQL so list queries enforce the exact same rule as single-item guards.
- **No-owner migration safety**: Migration v10 backfills `documents.owner_id` only when the earliest `'create'` revision's `created_by` still exists in `users.users`. Existing rows default to `7` (owner-only), so templates without a creator record remain reachable only by superusers until assigned an owner.
- **Service-layer `Legacy()` access**: `documents.services.create_document` and `create_document_template` have no request actor, so they call `setAccess(..., newAccess(nil, "", 0))` to grant `Legacy()` (`0777` User/Role/Other rwx; `All*` unset). HTTP create and duplicate handlers instead call `grantNew`, assigning the actor as owner with `default_document_permissions` / `default_template_permissions`.
- **Hardened Lua sandbox & cache**: Only `base`, `table`, `string`, and `math` are opened with a strict global allowlist. Precompiled `\x1bLua` chunks are rejected, `string.dump` is removed, `string.rep` is bounded by `MaxResultBytes` (`4 MiB`), and `pcall`/`xpcall` are wrapped so scripts cannot swallow instruction-limit (`1,000,000`), timeout (`2s`), or cancellation errors. Source is capped at `64 KiB` and conversion depth at `64`. Dense 1-based integer-keyed tables convert to `[]any`, exact integers (`|f| < 2^53`) to `int64`, and empty root tables to `map[string]any{}`.
- **Revision recording & conflict handling**: `updateDocumentFull` locks the row `FOR UPDATE`, compares `expectedUpdatedAt` at microsecond precision, and appends a revision only when content/metadata fields change (tag-only or template-only updates bump `updated_at` without a revision). Autosave updates coalesce into the latest revision when made by the same actor within `5m`. On conflict, `detailSubmit` returns HTTP 422 to re-render the HTML form, whereas `autosaveSubmit` returns HTTP 409 JSON.
- **Model vs. SQL schema nuances**: `models.documents.document_revision` omits the SQL `name` column (added in migration v9), and `models.documents.preferences` omits `default_document_permissions` / `default_template_permissions` (added in migration v10). Store helpers query those columns directly.
- **Document numbering**: `formatDocumentNumber` expands `{{FISCAL_CODE}}` (April 1–March 31 boundary), `{{YYYY}}`, `{{YY}}`, `{{MM}}`, `{{DD}}`, and `{{SEQ}}` in UTC. Previewing uses `COALESCE(MAX(id), 0) + 1` (minimum 1) without consuming `documents.document_number_seq`, while allocation calls `nextval('documents.document_number_seq')`.
- **Deterministic hook ordering**: `lua_env_patches`, `lua_tooltip_patches`, `text_template_patches`, `html_template_patches`, and `template_defaults_patches` execute in lexical key order; `detail_addons` and `template_detail_addons` sort by ascending `order`, breaking ties by lexical key order. All `Register*` helpers seed their map if `ProvidePhase` has not run yet.
- **Two-stage rendering & safe HTML**: `RenderDocumentHTML` executes Lua → `text/template` (with `text_template_patches`) → `larivmarkdown.RenderSafe` → `html/template` (cloned per render, with `html_template_patches`).
- **Status-preserving fragment rendering**: `renderPage` delegates HTTP 200 responses to `httplib.HTMLFragHandler`, but renders non-200 responses directly so validation/conflict status codes are preserved. `page.Modal` is enabled only for `GET` partial requests.
