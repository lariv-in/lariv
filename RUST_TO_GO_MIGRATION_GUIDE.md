# Rust to Go plugin migration guide

This guide covers porting a Rust plugin from `../lariv-rs/plugins/<name>` into the Go project at `plugins/<name>/`. It is built around the `core.App` bus, `pgdb` + `pgx/v5`, `http_server`, and `web_components`. It does not use the Rust capability and HList model, SeaORM, or HTMX.

Use these completed ports as references:

- [plugins/filesystem](plugins/filesystem) — full-featured CRUD, `pgdb.Model`, `public.ltree` hierarchy, Lucene search, lazy config-backed `Filestore`, nested pickers, modals, bus services (`filesystem.services.*`), mutation hooks (`filesystem.on_change`), and bus extension points (`sidebar_items`, `detail_actions`).
- [plugins/filesystem_sync](plugins/filesystem_sync) and [plugins/filesystem_sync_archive](plugins/filesystem_sync_archive) — reusable transactional in-place directory merge engine (`filesystem_sync.services.sync_directory`) preserving VNode IDs and `ON DELETE RESTRICT` foreign keys, typed `SyncError` codes across plugin boundaries, `go-extract` archive unpacking to `[]Entry`, SSE progress (`lariv-zip-progress`), and `filesystem.sidebar_items` integration.
- [plugins/users](plugins/users) — authentication, session guards, role catalog, route allowlists, CLI commands, RESTful verbs (`GET`/`POST`/`PUT`/`DELETE`/`QUERY`), and fine-grained fragments.
- [plugins/dashboard](plugins/dashboard) and [plugins/otp](plugins/otp) — minimal launchpad and cross-plugin consumer of `users` services over the bus.
- [plugins/logging](plugins/logging) and [plugins/lariv_jsondiff](plugins/lariv_jsondiff) — multi-schema audit triggers (`schema_name` + `table_name`), `pgdb.prepare_conn`, `migration.after`, JSONB Lucene search, detail page, and a bundled JS component plugin via `cmd/bundle`.
- [plugins/pwa](plugins/pwa) — multi-scope `[pwa]` + `[[pwa.apps]]` config, `head_nodes` + `topbar_buttons` integration, modular `/sw/*.js` service worker registry (`pwa.sw_modules`), `pwa.offline_views`, and `pwa.services.*` bus helpers.
- [plugins/website](plugins/website), [plugins/website_script_env](plugins/website_script_env), [plugins/lariv_grapejs](plugins/lariv_grapejs), and [plugins/lariv_markdown](plugins/lariv_markdown) — `httplib.Replace` on `GET /{$}` with fallback, public catch-all `/{path...}`, `RouteCache` for `html/template` + `website.template_funcs`, `filesystem.on_change` invalidation, bundled GrapesJS builder (`cmd/bundle`, `grapejs.{blocks,components,traits,themes}`), XSS-safe Markdown (`RenderSafe`), and a companion `<feature>_script_env` bridge plugin.
- [plugins/llm_assistant](plugins/llm_assistant) and [plugins/script_env](plugins/script_env) — `gorilla/websocket` real-time chat streaming (`TurnHub`), sandboxed Lua scripting (`yuin/gopher-lua` via `script_env.services.*`), `script_env.hitl` approval gates with host hooks (`script_env.services.set_hitl_hooks`), extensible `llm_assistant.tools`, Gemini Interactions API + file cache, session compaction, and skills ZIP import/export.

## Ground rules

- Cross-plugin imports follow the [Dependency rule](#dependency-rule).
- A type shared by two feature plugins lives in the owning plugin's `lib` package. The other plugin imports that package for the type or constant only. Examples: `AppTile` in [plugins/dashboard/lib/apps.go](plugins/dashboard/lib/apps.go), `SidebarItem` and `DetailAction` in [plugins/filesystem/lib/extensions.go](plugins/filesystem/lib/extensions.go), and `DetailLink` in [plugins/users/lib/allow.go](plugins/users/lib/allow.go).
- Never write inline SVG. Icons are `<lariv-icon name="...">`.
- Never hardcode a URL in a tile, link, form, or template. Raw path strings belong only in the plugin's route table (`routeSpecs` / `routeTable`). Resolve paths at request time with `httplib.Path`, `httplib.PathForKey`, `httplib.Key`, or `httplib.Template`.
- Don't touch the `.so` plugin build artifacts.
- Don't commit unless asked.
- Ask before dropping any Rust feature. Record every drop as a scope decision in the plan.

## Dependency rule

- Types, type aliases (including bus service function aliases such as `FindByIdentifierFunc`), and constants from another feature plugin: allowed.
- Functions and variables from another feature plugin: forbidden in general. Publish behavior on `core.App` using unnamed function types so consumers need no behavioral import. *(Note: `plugins/filesystem` currently calls `users.Roles` and `users.TitleOf` for `roles.lariv.catalog`, and its test helpers call `users.InstallRoleCatalog`; for new cross-plugin calls, prefer publishing functions on the bus.)*
- If a feature plugin wants to expose `script_env` bindings (including HITL-gated bindings) without coupling its core package to `lariv.script_env`, put the bridge in a companion `plugins/<name>_script_env` plugin that depends on `lariv.<name>` and `lariv.script_env` and calls `<name>.services.*` over the bus (as in [plugins/website_script_env](plugins/website_script_env)).
- Infrastructure and shared UI component plugins (`http_server`, `web_components`, `pgdb`, `migration`, `commands`, `config`, `script_env`, `lariv_codemirror`, `lariv_typst`, `lariv_jsondiff`, `lariv_grapejs`, `lariv_markdown`) and `core`: exempt from the cross-plugin import restriction, though any plugin that uses them must still declare them in `Dependencies` (`[]core.PluginMeta`).

### Dependency check

Run this from the Go project root, with `<feature>` replaced by the plugin name:

```bash
grep -rn '"github.com/lariv-in/lariv/plugins/' plugins/<feature>/ | grep -v -E '"github.com/lariv-in/lariv/plugins/(<feature>|http_server|web_components|pgdb|migration|commands|config|script_env|lariv_codemirror|lariv_typst|lariv_jsondiff|lariv_grapejs|lariv_markdown)/'
```

The pattern matches only quoted import paths, skipping `Url:` metadata strings and self-imports. Check every printed line by hand to confirm it is a type- or constant-only import. Run this before reporting back in Step 10.

## Translating `../lariv-rs/` concepts to Go

| Rust (`../lariv-rs/`) | Go (`plugins/<name>/`) | Notes |
| --- | --- | --- |
| `define_plugin_install!` | `main.go` (`GetPlugin()`), `lib/plugin.go` (`GetPlugin()`), `lib/provide.go`, `lib/register.go` | `main.go` delegates to `lib.GetPlugin()`; `Provide` seeds bus collections and registers JS components; `Register` calls `Install(app)`. |
| `StateHook`, `Cap<T>`, `CapStore`, Axum state structs | `core.App` bus (`GetItem[T]`, `SetItem`, `PopItem[T]`) | Drop state structs. Handlers read dependencies from `core.App` into a per-request `deps` struct ([handlers_common.go](plugins/filesystem/lib/handlers_common.go)). |
| `Run` initialization of clients/stores | Lazy `sync.Once` holder (`storeHolder`) | **Do not use a `Run` phase in feature plugins.** `lariv.commands` runs `serve` inside `Run` and blocks, so plugins ordered after `commands` never run `Run` while serving ([storage.go](plugins/filesystem/lib/storage.go)). |
| `define_plugin_routes!` + HTMX (`hx-*`, `SwapKey`, `fragment(...)`, `modal`, `fk_select`, CSRF tokens) | `httplib.Mount`, `httplib.Replace`, `httplib.PartialPath`, `httplib.NavPath`, `httplib.IsPartial`, `httplib.IsNav`, `route_keys/<owner>/<name>`, RFC 10008 `QUERY` (`httplib.MethodQuery`) | Mount separate partial (`/partials/...`) and nav (`/nav/...`) routes instead of content-negotiating on `Sec-Fetch-Dest`. Native web components use `fetchFragment`/`postFragment` in [lariv-runtime.js](plugins/web_components/lib/js/lariv-runtime.js). No HTMX or `SwapKey`. |
| SeaORM entities + `sea_orm_migration` + `ILIKE` | `pgx/v5` + `pgdb.Model` + `migration.Registry` + Lucene | Per-plugin PostgreSQL schemas; `EvaluateLuceneQuery` + `LuceneSchema`; `pgdb.BinarySize`; `public.ltree` instead of `parent_id` adjacency lists. |
| `RoleRegistryCap`, `RoleAuthorizationCap`, `RequireAuth`, `tokio::task_local!` | `roles.lariv.catalog`, `users.allowlists`, `users.guards.*`, `users.current_*` | Fetch guards and principal lookups from `core.App`. `users` exposes `SetAllowlist`, `Allowed`, `RequireRole`. |
| Maud templates, slots, `detail_actions`, `sidebar_items`, `user_detail_menu`, `login_links`, `<head>` slots | `templ` in `lib/fragments/*.templ`, `httplib.Register`, `webcomponents.Document`, `webcomponents.AddTopbarButton`, `webcomponents.AddHeadNode`, seeded bus maps | Extension maps are seeded in `Provide`, written in `Register`, and sorted deterministically by `(Order, Key)`. |
| `rune_env` (Rune scripts + HITL bindings) | `plugins/script_env` (sandboxed Lua via `yuin/gopher-lua` + `HITLHub`) | Register static or contextual bindings via `script_env.services.register_*` and HITL-gated functions via `script_env.services.register_hitl`. |
| `axum::extract::ws` WebSockets | `gorilla/websocket` + bus hub (e.g. `llm_assistant.turn_hub`) | Upgrade inside the guarded route handler; stream turn events through a shared hub. |
| `config(Tag, Struct)` | `app.SetItem(&cfg, "config", "<name>")` | `lariv.config` decodes `[<name>]` from `config.toml` into that pointer during `Run`. |
| `commands(cli::Hook)` | `cmdlib.Register(app, cobraCmd)` | Register Cobra commands during `Register` ([commands.go](plugins/users/lib/commands.go)). |

### Route and feature simplifications seen in completed ports

- **Users**: RESTful verbs on `/users/{id}` (`GET`/`PUT`/`DELETE`), `/users/new`, `/users/{id}/password`, and `DELETE /users/logout` replace `/users/u/{id}`, POST delete, and `/users/success`.
- **Filesystem**: Folder detail and contents are unified onto `/dashboard/filesystem` and `/dashboard/filesystem/{id}` (no separate `/browse/{parent_id}`); Typst previews render client-side via `<lariv-typst>` on `/dashboard/filesystem/{id}/pdf` (no server-side `/pdf/file`); every listing and picker route pairs `GET` and `QUERY`; folder/selection `.zip` downloads remain in `lariv.filesystem`, while archive syncing is separated into `lariv.filesystem_sync` (shared in-place directory merge engine for archive/git syncs) and `lariv.filesystem_sync_archive` (upload modal/page, `go-extract` adapter, SSE progress).
- **Website**: Replaces Rust `website::rune_env` with `plugins/website_script_env` (Lua and HITL bindings via `script_env`), overrides `GET /{$}` via `httplib.Replace` with fallback to the prior root handler, caches parsed `html/template`s and theme assets in `website.route_cache` invalidated on `filesystem.on_change`, and delegates GrapesJS assets/catalog/publishing to `lariv.grapejs` and safe Markdown rendering to `lariv.markdown`.
- **PWA**: Uses `head_nodes` (`pwa.head`) and `topbar_buttons` (`pwa.install`) instead of Rust head slots, exposes `pwa.services.*` for path-aware manifest/favicon/Apple/SW resolution across `[pwa]` and `[[pwa.apps]]`, and replaces static SW files with `pwa.sw_modules` (`/sw/*.js`) and `pwa.offline_views`.
- **LLM Assistant**: Replaces Rust `rune_env` with `lariv.script_env` (Lua + `HITLHub`), streams turns over `gorilla/websocket` via `TurnHub`, plugs into `script_env.services.set_hitl_hooks` for approval prompts and audit persistence, and exposes `llm_assistant.tools` as a bus extension map.

## Step 1: Read the Rust plugin and inventory it

- Read `lib.rs`, `routes.rs`, `state.rs`, `config.rs`, `apps.rs`, `keys.rs`, `forms.rs`, `entities/`, `migrations/`, `handlers/`, `templates/`, and any extension files (`sidebar_items.rs`, `detail_actions.rs`, `user_detail_menu.rs`, `create_modals.rs`) in `../lariv-rs/plugins/<name>/src/`.
- List every route (method, path, guard/role allowlist, response mode), entity/migration, config key, CLI command, template, slot/extension point, and capability consumed.
- Grep for `lariv_plugin_` and `lariv_core::` to find every cross-plugin reference. Each becomes a bus key, a route name, or a shared type.
- Decide keep, drop, or defer for each item. Ask the user about anything you want to drop.

## Step 2: Scaffold the plugin

- Generate the fingerprint with `uuidgen -r`. It must be a v4 UUID.
- Write `plugins/<name>/lib/plugin.go` with `GetPlugin()`. Set `Name: "lariv.<name>"`, `Version: "v0.0.1"`, `Fingerprint`, and `Url: "https://github.com/lariv-in/lariv/plugins/<name>"`. Write `plugins/<name>/main.go` with a single-line `func GetPlugin() core.Plugin { return lib.GetPlugin() }`.
- Copy each dependency's `PluginMeta` verbatim from that plugin's own `lib/plugin.go`. `ValidatePlugins` compares the whole struct, including `Url`. Any plugin that writes into another plugin's bus keys, references another plugin's table in a migration foreign key, or uses elements/helpers from `lariv.codemirror` / `lariv.typst` / `lariv.jsondiff` / `lariv.grapejs` / `lariv.markdown` / `lariv.script_env` must list it in `Dependencies` so topological sort orders them correctly.
- Write `lib/provide.go` when the plugin seeds bus extension maps or registers its own web components: seed bus maps and call `RegisterComponents(app)` in `Begin`, and delete the plugin's own top-level bus key in `End` (leaving shared keys such as `routes`, `html_frags`, `web_components`, `topbar_buttons`, `head_nodes`, `migrations`, `config`, `models`, and `dashboard` intact). Plugins without seeded maps or JS components (such as `plugins/users`) omit `lib/provide.go`.
- Write `lib/register.go`: call `Install(app)` in `Begin`.
- Write `generate.go` (`//go:generate go generate ./lib/...`) and `lib/fragments/generate.go` (`//go:generate templ generate -lazy`). For bundled JS component plugins using `web_components/cmd/bundle` (like `lariv_typst`, `lariv_codemirror`, `lariv_jsondiff`, `lariv_grapejs`), put `//go:generate` only in `lib/generate.go` and omit a root `generate.go` so `go generate` at the plugin root does not unconditionally rewrite `lib/js/*.js` under `watchexec`.

## Step 3: Define the bus contract and config

- Use the plugin name as the bus namespace, for example `"filesystem"` or `"users"`.
- Collections are `*map[string]any`, seeded in `Provide` as `&map[string]any{}`. Writes use `app.SetItem(value, "ns", "coll", key)`, which is idempotent on the same key. When reading collections back, sort entries deterministically by `(Order, Key)` or key name.
- `GetItem[T]` must match the stored type exactly:
  - Guards use the unnamed type `func(*core.App, http.Handler) http.Handler`.
  - Principal lookups use unnamed types such as `func(context.Context) (int64, string, bool, bool)` (`users.current_user`).
  - Cross-plugin services use matching function types (`users.services.*`, `filesystem.services.*`, `filesystem_sync.services.*`, `website.services.*`, `script_env.services.*`, `pwa.services.*`, `llm_assistant.services.*`).
  - For cross-plugin error classification, return `(bool, error)` from auth checks or define an exported error struct with typed `ErrorCode` constants (matched via `errors.As`) instead of sentinel `var`s, keeping imports strictly type/constant-only under the [Dependency rule](#dependency-rule).
- Document every **Consumed** and **Published** key in a comment block in `lib/bus.go` (see [plugins/filesystem/lib/bus.go](plugins/filesystem/lib/bus.go) and [plugins/users/lib/bus.go](plugins/users/lib/bus.go)).
- For plugin configuration, define a struct with `toml:"..."` tags, seed a pointer with defaults via `app.SetItem(&cfg, "config", "<name>")` in `Register`, and wrap any client or backend that reads it in a lazy `sync.Once` holder (never a `Run` phase).

## Step 4: Database migrations, `pgdb.Model`, and search

- Register schema migrations in `Install` via `registry.Add("<name>", migration.Migration{Name, Version, Up, Down})` on the `"migrations"` registry.
- `pgx` uses the extended query protocol and rejects multiple SQL statements in one `Exec`. Put statements in a slice and execute them one by one.
- During `Up`, `search_path` is set only to the plugin's own schema (`<name>`). Always schema-qualify extensions (`CREATE EXTENSION IF NOT EXISTS pg_trgm WITH SCHEMA public`), `public.ltree`, `public.gin_trgm_ops`, `public.nlevel`, `public.subpath`, and cross-schema foreign keys (e.g. `REFERENCES users.users(id)`).
- Register a `*pgdb.Model` at `"models", "<ns>", "<model>"` with `Schema`, `Table`, `DefaultSearchField`, `LuceneExclude`, and typed `*pgdb.Field[T]` fields.
  - Exclude secret or internal columns (such as `password`, `password_salt`, `file_path`, `size_bytes`) via `LuceneExclude`. Every excluded name must match a field in `Fields` or `LuceneSchema()` fails with `ErrUnknownLuceneExclude`.
  - Use `Expression` on a field for read expressions (e.g. `path::text` or `filesystem.decode_label(path)`), and `Computed` + `ComputeNeeds` + `Compute` for computed Lucene fields (such as folder total `size`).
  - Use `pgdb.BinarySize` for byte-count fields: `String()` formats IEC units (`B`, `KiB`–`EiB`), while Lucene parses `b`, IEC (`kib`–`eib`), and SI (`kb`–`eb`) case-insensitively.
  - Use `m.TableIdent()` in raw SQL so the model remains the single source of truth for the table name.
- For tree hierarchies, prefer `public.ltree` over `parent_id` adjacency lists, with encoded labels and an `IMMUTABLE` `decode_label(public.ltree)` function backing a GIN trigram index.
- **Scope subtree searches**: when searching from inside a folder/parent node, filter descendants strictly inside that node (`path <@ $N::public.ltree AND path <> $N::public.ltree`), while searching from the root searches the whole tree.

## Step 5: Routes, guards, and HTTP handling

- Keep all raw paths in one `routeSpecs()` or `routeTable` slice in `lib/routes.go` and mount them with `httplib.Mount(app, routeOwner, name, method, path, handlerFactory)`. When overriding an existing route (such as `GET /{$}` in `website`), use `httplib.Replace` and capture the previous `core.AppGetter[httplib.Route]` from `"routes"` as a fallback.
- **Separate routes for partials and nav**: mount dedicated partial and page-navigation routes for every page route rather than overloading a single URL with `Sec-Fetch-Dest` / `wantsDocument(r)`. For each `GET` or `QUERY` route, also mount `spec.name + "_partial"` at `httplib.PartialPath(spec.path)` (`/partials/...`); for each `GET` route, also mount `spec.name + "_nav"` at `httplib.NavPath(spec.path)` (`/nav/...`) (see [plugins/finance_accounts/lib/routes.go](plugins/finance_accounts/lib/routes.go) and [plugins/finance_products/lib/routes.go](plugins/finance_products/lib/routes.go)).
- Fetch guards from the bus (`users.guards.auth`, `users.guards.optional_auth`) inside the route's handler factory, never at install time, so plugin order does not matter.
- Use `"/{$}"` for the exact root. Plain `"/"` catches every unmatched URL.
- Pair `GET` and `httplib.MethodQuery` (`QUERY`) on list, browse, and picker routes (along with their `_partial` counterparts). Read query/form parameters with a shared `requestValues(r)` helper that reads `QUERY` urlencoded/multipart bodies (falling back to URL query parameters such as `for` and `exclude` on the action URL), `GET` URL queries, or `POST`/`PUT` form bodies (see [plugins/filesystem/lib/form.go](plugins/filesystem/lib/form.go)).
- Resolve links at request time with `httplib.Path(app, owner, name, values...)`, `httplib.PathForKey`, `httplib.Key`, and `httplib.Template` so routes remain relocatable via `httplib.RelocateOwner`.
- Distinguish full-page requests, page-navigation partials, and body/modal partials using `httplib.IsNav(r)` (`GET` on `/nav/...`) and `httplib.IsPartial(r)` (`/partials/...` or non-`GET` methods such as `QUERY`/`POST`): render `FragNav` when `httplib.IsNav(r)`, `FragBody` when `httplib.IsPartial(r)`, and the full document shell (`FragDocument`) otherwise (see [plugins/finance_accounts/lib/render.go](plugins/finance_accounts/lib/render.go)).
- Only wrap modal forms in `<lariv-modal>` on `GET` when `httplib.IsPartial(r)` is true. A failed `POST` (`422`) replaces the form in place inside the existing modal and must not wrap it in a second `<lariv-modal>`.
- **Form error reporting**: log `500`-classified errors with action/request context (`log.Printf`), surface the real error message in form banners and SSE failure events instead of generic placeholders like `"Something went wrong. Try again."`, and always return HTTP `422` when re-rendering a form with an error (`lariv-form.js` swaps the DOM only on `2xx` and `422`).
- Redirect successful form submissions with `http.StatusSeeOther` (`303`). `fetchFragment` and `postFragment` in `lariv-runtime.js` follow redirects via `location.assign`.
- If the plugin appears on the dashboard launchpad, register a `dashboard.AppTile` under `"dashboard", "apps", tile.Key` with `Route` set from `httplib.Key(...)` after mounting routes.

## Step 6: Rendering, templates, and web components

- **Document shell & `<head>` script injection**:
  - Place `@webcomponents.Slot()` inside `<head>`: `<head><meta charset="utf-8"><title>...</title>@webcomponents.Slot()</head>`.
  - Use `<lariv-layout-topbar>` (which injects the global `html, body` reset CSS) with `<div slot="topbar" style="display: flex; align-items: center; gap: 0.5rem;">@webcomponents.TopbarButtons(app) @Child(app, ctx, "lariv.users.topbar")</div>`, and `<lariv-layout-sidebar slot="main">` (`sidebar`, `crumbs`, `main` slots). Use `<lariv-layout-card>` for standalone auth/card pages.
  - Render full pages through `webcomponents.Document(app, reg, page)`. It injects `<script type="application/json" data-lariv-routes>`, `<script type="module">` tags for every used custom element, and all registered `head_nodes` (e.g., `pwa.head`) into `<head>` (at `Slot()` if inside `<head>`, otherwise before `</head>`, or prepended at byte 0 if there is no `<head>`/`<html>`). Duplicate `Slot()` markers fail with `*SlotError`. Plugins contributing `<head>` tags on full documents register a fragment with `webcomponents.AddHeadNode` and read `httplib.RequestPathFromContext(ctx)` if path-scoped.
  - **Wrap dynamically fetched partial, modal, and picker fragments in `webcomponents.Document(app, reg, ...)` too**, without `@webcomponents.Slot()`. `fragmentFromResponse` in `lariv-runtime.js` loads `<script>` tags from both `doc.head` and `doc.body` when inserting fragments.
  - Every custom element in the rendered HTML must be registered in `web_components`, or rendering fails with `*NotFoundError`.
- **Fragment registration**:
  - Name fragments `"lariv.<name>.<frag>"` and register them with `httplib.Register`.
  - Prefer the two-fragment pattern (`lariv.<name>.document` + `lariv.<name>.body` reading a `fragments.Page` from context, as in `filesystem`) unless other plugins need to embed individual sub-fragments by name (as in `users` with `lariv.users.topbar`).
  - Serve `200` responses by attaching the app with `httplib.ContextWithApp` and delegating to `httplib.HTMLFragHandler(name)`. Render non-`200` statuses (`422`, `401`, `403`, `404`) directly so status codes and validation errors reach the client intact.
  - Embed child fragments by name with a `Child(app, ctx, name)` helper, as in [plugins/dashboard/lib/fragments/child.go](plugins/dashboard/lib/fragments/child.go).
- **Tables, search, and UI conventions**:
  - Reuse existing components from `web_components` (`lariv-layout-*`, `lariv-container-*`, `lariv-detail*`, `lariv-table*`, `lariv-selection*`, `lariv-action-menu`, `lariv-button-*`, `lariv-field-*`, `lariv-input-*`, `lariv-label-*`, `lariv-breadcrumbs*`, `lariv-sidebar-menu*`, `lariv-modal`, `lariv-icon`, `lariv-theme-toggle`), `lariv_codemirror` (`lariv-codemirror-singleline`, `lariv-input-code-textarea`), `lariv_typst` (`lariv-typst`), `lariv_jsondiff` (`lariv-json-diff`), `lariv_grapejs` (`lariv-grapejs`), `pwa` (`lariv-pwa-install`), and `llm_assistant` (`lariv-llm-chat`, `lariv-llm-chat-toggle`), and `lariv_markdown` (`RenderSafe`) for XSS-safe Markdown rendering.
  - Wrap listing tables in `<lariv-form method="QUERY" action={ ... }>` + `<lariv-table views="Grid,list" view="list" storage-key="<unique-key>">`. **Always set a distinct `storage-key`** on every `<lariv-table>` (e.g. `"filesystem-list"`, `"filesystem-picker"`) so view mode and enabled columns persist per table in `localStorage`. Because `lariv-form` submits `QUERY` requests as `multipart/form-data`, parse `QUERY` bodies with `multipart.NewReader` (falling back to `url.ParseQuery`), not `url.ParseQuery` alone.
  - **Table row links**: link listing rows (`<lariv-table-row href={ ... }>`) to the row's own detail page; do not replace row navigation by linking individual cells to foreign-key targets (show foreign-key links as `<lariv-field-link>` on the detail page instead).
  - Every UI table must expose **all** of the resource's columns (as `webcomponents.ColumnSpec` / `ColumnOption` entries), include the header column enabled-disabler `<lariv-table-enabled-columns slot="actions">` (column checkboxes with string keys `data-column="<key>"` and `checked?={ col.Enabled }` + `<button type="button" data-reset>Reset</button>`), include the Lucene search bar `<lariv-codemirror-singleline slot="search" name="q" language="lucene" schema={ v.Schema } value={ v.Query }>`, and include `<lariv-table-pagination slot="pagination">`. Parse `columns` on the server with `webcomponents.ParseColumns(values.Get("columns"), specs)`, query/compute and render only the enabled columns in `<lariv-table-row header>` and data rows, and preserve `columns` in sort and pagination URLs.
  - **Role fields**: render a read-only `<lariv-input-select>` populated from `users.Roles(app)` (never free-text `<lariv-input-text>`), and validate submitted role names server-side against the catalog.
  - **Detail pages**: do **not** add "Back to ..." buttons in `<lariv-detail-header>`; navigation back to parent pages uses breadcrumbs (`<lariv-breadcrumbs>`) and the parent sidebar menu. Render foreign-key links with `<lariv-field-link label="..." href={ ... }>` (which links `[part="body"]`, keeping the label muted), falling back to `<lariv-field-text>` when no URL is available. Render permissions in plain English (e.g. `Permissions.Describe()`), not Unix `rwx` masks.
  - **Properly formed sidebar**: inside `<lariv-layout-sidebar slot="main" data-lariv-title={ ... }>`, populate `<div slot="sidebar">` with `<lariv-sidebar-menu title={ section.Title }>` sections containing `<lariv-sidebar-menu-item href={ item.Href } active?={ item.Active }>{ item.Title }</lariv-sidebar-menu-item>`, `<lariv-sidebar-menu-modal-item href={ item.Href }>{ item.Title }</lariv-sidebar-menu-modal-item>`, and/or `<lariv-sidebar-menu-dropdown title={ item.Title } open?={ item.Open }>` (with `open` set when a child item is active and `active` set on the current item). Stack `<lariv-sidebar-menu>` sections with the current item's menu at the top and parent/ancestor/module/list menus below it (see [plugins/finance_accounts/lib/fragments/layout.templ](plugins/finance_accounts/lib/fragments/layout.templ) and [plugins/filesystem/lib/fragments/layout.templ](plugins/filesystem/lib/fragments/layout.templ)).
  - **Grouped permission/action forms**: group checkboxes under `<lariv-label-newline title="...">` subheadings, and expose secondary submit actions (such as recursive apply) as separate `<lariv-button-submit name="..." value="1" variant="outline">` buttons (handled via `lariv-form.submitWith(submitter)`).
  - **Pickers**: give all picker tables (`PickerPage`) full feature parity with regular listing tables — **all** columns exposed, the header column enabled-disabler (`<lariv-table-enabled-columns slot="actions">`), Lucene `QUERY` search (`<lariv-codemirror-singleline slot="search" name="q" language="lucene" ...>`), Grid/List switcher (`views="Grid,list"`) with a separate `storage-key`, and pagination. For hierarchical pickers, also include nested folder navigation (`data-lariv-reload`), breadcrumbs, an **Up** button (`up-href` walking ancestors to the nearest accessible parent), search scoped to the current folder, in-picker create (`?picker=1`), `exclude`, and `multi=1`.
- **Plugin-owned JavaScript**:
  - Put `.js` files in `lib/js/`, embed with `//go:embed js/*`, and call `webcomponents.Register` in the `Provide` phase (tag must contain a hyphen). Relative ES imports like `./lariv-icon.js` or `./lariv-runtime.js` resolve through `/web-components/{name}`.
- **CSS & layout notes**:
  - A component's internal fixed sizes cannot be stretched from outside. For tiles, use plain links styled by the grid component.
  - Block wrappers stack their children; use a flex wrapper in slots like `topbar`.
  - Cap width on the component host itself, not on an outer wrapper.

## Step 7: Templ

- Put `.templ` files in `lib/fragments/`, with view structs in `view.go` and `//go:generate templ generate -lazy` in `lib/fragments/generate.go`.
- Run `/home/sandy/go/bin/templ generate -lazy -path plugins/<name>/lib/fragments` (or `go generate ./plugins/<name>/...`). The templ version must match `go.mod`, which is `v0.3.1118`.
- Commit the generated `*_templ.go` files next to their sources.

## Step 8: Tests

- Write non-DB unit, handler, and markup tests (`lib/*_test.go` and `lib/fragments/*_test.go`) with a `newTestApp(t)` helper (see [plugins/filesystem/lib/helpers_test.go](plugins/filesystem/lib/helpers_test.go)). It seeds `routes`, `html_frags`, `migrations`, `config`, `dashboard.apps`, `web_components`, `webcomponents.RegisterEmbedded`, `webcomponents.RegisterRoutes`, `webcomponents.SeedTopbarButtons` (and `webcomponents.SeedHeadNodes` if testing `head_nodes`), any needed UI/infrastructure plugins (such as `codemirror` or `scriptenv.Install`), stub `users.guards.auth` / `users.current_user` / `lariv.users.topbar`, stub external routes (`users.select`, `users.user`), and then calls `RegisterComponents`, `SeedExtensions`, and `Install`.
- Write Postgres integration tests (`db_test.go`, `handlers_db_test.go`) gated on an environment variable such as `<PLUGIN>_TEST_DSN` (`t.Skipf` when unset) that recreate throwaway schemas and run the plugin's `Up` migrations.
- Cover: authorization and visibility filtering, same-key overwrite and extension ordering, route resolution and guards, full-page `GET` vs `_partial` vs `_nav` vs `QUERY` vs `POST` `422` (verifying no double `<lariv-modal>` and that full-page routes still return the full shell even when `Sec-Fetch-Dest: empty`), scoped subtree search, role catalog validation, and rendered markup (expected custom elements, all table/picker columns, `<lariv-table-enabled-columns>`, search input, properly formed `<lariv-sidebar-menu>` sections, `storage-key`, scripts in `<head>`, and no `<svg>`).
- Never import another feature plugin's functions in tests (unless stubbing catalog data); stub its bus entries and routes instead.

## Step 9: Verify

- Run `gofmt -l plugins/<name>`.
- Run `go vet ./plugins/<name>/lib/...`.
- Run `go test ./plugins/<name>/lib/...` (use `/...` so `lib/fragments` tests also run).
- `go build` on the plugin's `package main` fails with `function main is undeclared`. That is expected, so vet and test the `lib` packages instead.
- Run the [Dependency check](#dependency-check).
- If you touched another plugin, run its tests too. `TestListQueryLuceneFilter` in `plugins/users/lib` already fails and is unrelated.

## Step 10: Report back

- List the files added and changed, the bus keys consumed and published, the routes mounted, any Rust features dropped or changed, the icon names that still need checking against Tabler, and whether the pages were checked in a browser.

## Pitfalls seen in the ports

- **Blocking `Run` phase**: `lariv.commands` runs `serve` inside `Run` and blocks, so feature plugins ordered after `commands` cannot rely on `Run`. Seed config defaults in `Register` and initialize backends lazily with `sync.Once`.
- **Web component script placement**: `@webcomponents.Slot()` goes inside `<head>` on full pages (never at the bottom of `<body>`), is omitted on partial fragments, and partial/modal fragments still go through `webcomponents.Document`.
- **Double `<lariv-modal>` on `422` and overloaded partial routes**: mount separate `_partial` (`httplib.PartialPath`) and `_nav` (`httplib.NavPath`) routes instead of switching on `Sec-Fetch-Dest`, and wrap modal forms in `<lariv-modal>` only on `GET` when `httplib.IsPartial(r)` is true, never on `POST` error re-renders.
- **Table `localStorage` collisions**: every `<lariv-table>` needs a unique `storage-key` (separate keys for main listing and picker tables).
- **`pgx` and per-plugin `search_path`**: run one SQL statement per `tx.Exec`, and schema-qualify `public.*` extensions/types/functions and cross-schema foreign keys inside migrations.
- **`LuceneExclude` discipline**: exclude secret or internal columns (`password`, `password_salt`, `file_path`, `size_bytes`) and verify exact field spellings so `LuceneSchema()` does not fail with `ErrUnknownLuceneExclude`.
- **Scoped subtree search**: searching inside a directory must filter `path <@ $N::public.ltree AND path <> $N::public.ltree` so neither sibling trees nor the directory itself match.
- **Role and permission UX**: use catalog-backed `<lariv-input-select>` + server validation instead of free-text role inputs; group permission checkboxes under `<lariv-label-newline>`; use separate `<lariv-button-submit name="..." value="1">` buttons for recursive actions; render owner foreign keys with `<lariv-field-link>` and human-readable permission text via `Describe()`.
- **Layout & ordering**: fixed-height components cannot be resized from outside (use plain links for grid tiles); block wrappers stack children (use flex in topbar); cap width on the component host; `<lariv-layout-topbar>` owns the `html, body` page reset; plugins writing into another plugin's bus keys must depend on it in `Dependencies`.
- **Root `generate.go` on `cmd/bundle` plugins**: put `//go:generate` only in `lib/generate.go` and omit a root `generate.go` so `go generate` at the plugin root does not unconditionally rewrite `lib/js/*.js` and trigger infinite `watchexec` rebuild loops.
- **Detail page navigation & sidebar order**: do not put "Back to ..." buttons in `<lariv-detail-header>`, stack the current item's `<lariv-sidebar-menu>` on top of parent menus, and link listing table rows to their own detail page rather than foreign-key targets.
- **Destructive directory sync vs. `ON DELETE RESTRICT` foreign keys**: never implement folder syncs (archive, git, etc.) by deleting all children and re-inserting them; downstream tables (such as `website.db_routes.page_id`) hold `ON DELETE RESTRICT` foreign keys to `filesystem.filesystem_nodes(id)`. Route directory syncs through `filesystem_sync.services.sync_directory`, which keeps matching directories/files (preserving `id`, `owner_id`, `role`, `permissions`), skips unchanged files, updates changed files in place, and deletes only truly absent or kind-mismatched nodes.
- **Swallowed errors and non-`422` form responses**: never replace unexpected errors with `"Something went wrong. Try again."` without logging, and never return `409`/`500` when re-rendering a `<lariv-form>` error — `lariv-form.js` ignores non-`2xx`/`422` responses.
- **Cross-plugin sentinel `var` errors**: never import `var Err...` from another feature plugin; expose `(bool, error)` bus services or exported error struct types + `ErrorCode` constants (`errors.As`) instead.

## Flow of the phases

```mermaid
flowchart LR
  Provide["Provide: seed bus maps & register JS components"] --> Register["Register: lib.Install (config, models, migrations, routes, fragments, tiles, commands)"]
  Register --> Run["Run: config.toml decode, DB connect, migrations, serve"]
  Run --> Serve["Serve: lazy init, resolve route names & bus guards, inject scripts in head"]
```
