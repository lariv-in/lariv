# Rust to Go plugin migration guide

This guide covers porting a Rust plugin from `../lariv-rs/plugins/<name>` into the Go project at `plugins/<name>/`. It is built around the `core.App` bus, `pgdb` + `pgx/v5`, `http_server`, and `web_components`. It does not use the Rust capability and HList model, SeaORM, or HTMX.

Use these completed ports as references:

- [plugins/filesystem](plugins/filesystem) — full-featured CRUD, `pgdb.Model`, `public.ltree` hierarchy, Lucene search, lazy config-backed `Filestore`, nested pickers, modals, SSE progress, custom JS elements, and bus extension points (`sidebar_items`, `detail_actions`).
- [plugins/users](plugins/users) — authentication, session guards, role catalog, route allowlists, CLI commands, RESTful verbs (`GET`/`POST`/`PUT`/`DELETE`/`QUERY`), and fine-grained fragments.
- [plugins/dashboard](plugins/dashboard) and [plugins/otp](plugins/otp) — minimal launchpad and cross-plugin consumer of `users` services over the bus.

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
- Infrastructure and shared UI component plugins (`http_server`, `web_components`, `pgdb`, `migration`, `commands`, `config`, `lariv_codemirror`, `lariv_typst`) and `core`: exempt.

### Dependency check

Run this from the Go project root, with `<feature>` replaced by the plugin name:

```bash
grep -rn '"github.com/lariv-in/lariv/plugins/' plugins/<feature>/ | grep -v -E '"github.com/lariv-in/lariv/plugins/(<feature>|http_server|web_components|pgdb|migration|commands|config|lariv_codemirror|lariv_typst)/'
```

The pattern matches only quoted import paths, skipping `Url:` metadata strings and self-imports. Check every printed line by hand to confirm it is a type- or constant-only import. Run this before reporting back in Step 10.

## Translating `../lariv-rs/` concepts to Go

| Rust (`../lariv-rs/`) | Go (`plugins/<name>/`) | Notes |
| --- | --- | --- |
| `define_plugin_install!` | `main.go` (`GetPlugin()`), `provide.go`, `register.go` | `Provide` seeds bus collections and registers JS components; `Register` calls `lib.Install(app)`. |
| `StateHook`, `Cap<T>`, `CapStore`, Axum state structs | `core.App` bus (`GetItem[T]`, `SetItem`, `PopItem[T]`) | Drop state structs. Handlers read dependencies from `core.App` into a per-request `deps` struct ([handlers_common.go](plugins/filesystem/lib/handlers_common.go)). |
| `Run` initialization of clients/stores | Lazy `sync.Once` holder (`storeHolder`) | **Do not use a `Run` phase in feature plugins.** `lariv.commands` runs `serve` inside `Run` and blocks, so plugins ordered after `commands` never run `Run` while serving ([storage.go](plugins/filesystem/lib/storage.go)). |
| `define_plugin_routes!` + HTMX (`hx-*`, `SwapKey`, `fragment(...)`, `modal`, `fk_select`, CSRF tokens) | `httplib.Mount`, `route_keys/<owner>/<name>`, RFC 10008 `QUERY` (`httplib.MethodQuery`), `Sec-Fetch-Dest` (`wantsDocument`) | Native web components use `fetchFragment`/`postFragment` in [lariv-runtime.js](plugins/web_components/lib/js/lariv-runtime.js). No HTMX or `SwapKey`. |
| SeaORM entities + `sea_orm_migration` + `ILIKE` | `pgx/v5` + `pgdb.Model` + `migration.Registry` + Lucene | Per-plugin PostgreSQL schemas; `EvaluateLuceneQuery` + `LuceneSchema`; `pgdb.BinarySize`; `public.ltree` instead of `parent_id` adjacency lists. |
| `RoleRegistryCap`, `RoleAuthorizationCap`, `RequireAuth`, `tokio::task_local!` | `roles.lariv.catalog`, `users.allowlists`, `users.guards.*`, `users.current_*` | Fetch guards and principal lookups from `core.App`. `users` exposes `SetAllowlist`, `Allowed`, `RequireRole`. |
| Maud templates, slots, `detail_actions`, `sidebar_items`, `user_detail_menu`, `login_links` | `templ` in `lib/fragments/*.templ`, `httplib.Register`, `webcomponents.Document`, `webcomponents.AddTopbarButton`, seeded bus maps | Extension maps are seeded in `Provide`, written in `Register`, and sorted deterministically by `(Order, Key)`. |
| `config(Tag, Struct)` | `app.SetItem(&cfg, "config", "<name>")` | `lariv.config` decodes `[<name>]` from `config.toml` into that pointer during `Run`. |
| `commands(cli::Hook)` | `cmdlib.Register(app, cobraCmd)` | Register Cobra commands during `Register` ([commands.go](plugins/users/lib/commands.go)). |

### Route and feature simplifications seen in completed ports

- **Users**: RESTful verbs on `/users/{id}` (`GET`/`PUT`/`DELETE`), `/users/new`, `/users/{id}/password`, and `DELETE /users/logout` replace `/users/u/{id}`, POST delete, and `/users/success`.
- **Filesystem**: Folder detail and contents are unified onto `/dashboard/filesystem` and `/dashboard/filesystem/{id}` (no separate `/browse/{parent_id}`); Typst previews render client-side via `<lariv-typst>` on `/dashboard/filesystem/{id}/pdf` (no server-side `/pdf/file`); every listing and picker route pairs `GET` and `QUERY`.

## Step 1: Read the Rust plugin and inventory it

- Read `lib.rs`, `routes.rs`, `state.rs`, `config.rs`, `apps.rs`, `keys.rs`, `forms.rs`, `entities/`, `migrations/`, `handlers/`, `templates/`, and any extension files (`sidebar_items.rs`, `detail_actions.rs`, `user_detail_menu.rs`, `create_modals.rs`) in `../lariv-rs/plugins/<name>/src/`.
- List every route (method, path, guard/role allowlist, response mode), entity/migration, config key, CLI command, template, slot/extension point, and capability consumed.
- Grep for `lariv_plugin_` and `lariv_core::` to find every cross-plugin reference. Each becomes a bus key, a route name, or a shared type.
- Decide keep, drop, or defer for each item. Ask the user about anything you want to drop.

## Step 2: Scaffold the plugin

- Generate the fingerprint with `uuidgen -r`. It must be a v4 UUID.
- Write `plugins/<name>/main.go` with `GetPlugin()`. Set `Name: "lariv.<name>"`, `Version: "v0.0.1"`, `CompilerVersion: runtime.Version()`, `Fingerprint`, and `Url: "https://github.com/lariv-in/lariv/plugins/<name>"`.
- Copy each dependency's `PluginMeta` verbatim from that plugin's own `main.go`. `ValidatePlugins` compares the whole struct, including `Url` and `CompilerVersion`. Any plugin that writes into another plugin's bus keys, references another plugin's table in a migration foreign key, or uses elements from `lariv.codemirror` / `lariv.typst` must list it in `Dependencies` so topological sort orders them correctly.
- Write `provide.go` when the plugin seeds bus extension maps or registers its own web components: seed bus maps and call `RegisterComponents(app)` in `Begin`, and delete the plugin's own top-level bus key in `End` (leaving shared keys such as `routes`, `html_frags`, `web_components`, `topbar_buttons`, `migrations`, `config`, `models`, and `dashboard` intact). Plugins without seeded maps or JS components (such as `plugins/users`) omit `provide.go`.
- Write `register.go`: call `lib.Install(app)` in `Begin`.
- Write `generate.go` (`//go:generate go generate ./lib/...`) and `lib/fragments/generate.go` (`//go:generate templ generate`).

## Step 3: Define the bus contract and config

- Use the plugin name as the bus namespace, for example `"filesystem"` or `"users"`.
- Collections are `*map[string]any`, seeded in `Provide` as `&map[string]any{}`. Writes use `app.SetItem(value, "ns", "coll", key)`, which is idempotent on the same key. When reading collections back, sort entries deterministically by `(Order, Key)` or key name.
- `GetItem[T]` must match the stored type exactly:
  - Guards use the unnamed type `func(*core.App, http.Handler) http.Handler`.
  - Principal lookups use unnamed types such as `func(context.Context) (int64, string, bool, bool)` (`users.current_user`).
  - Cross-plugin services use matching function types (`users.services.*`).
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

- Keep all raw paths in one `routeSpecs()` or `routeTable` slice in `lib/routes.go` and mount them with `httplib.Mount(app, routeOwner, name, method, path, handlerFactory)`.
- Fetch guards from the bus (`users.guards.auth`, `users.guards.optional_auth`) inside the route's handler factory, never at install time, so plugin order does not matter.
- Use `"/{$}"` for the exact root. Plain `"/"` catches every unmatched URL.
- Pair `GET` and `httplib.MethodQuery` (`QUERY`) on list, browse, and picker routes. Read query/form parameters with a shared `requestValues(r)` helper that reads `QUERY` urlencoded/multipart bodies (falling back to URL query parameters such as `for` and `exclude` on the action URL), `GET` URL queries, or `POST`/`PUT` form bodies (see [plugins/filesystem/lib/form.go](plugins/filesystem/lib/form.go)).
- Resolve links at request time with `httplib.Path(app, owner, name, values...)`, `httplib.PathForKey`, `httplib.Key`, and `httplib.Template` so routes remain relocatable via `httplib.RelocateOwner`.
- Distinguish full-page navigation from partial/modal fetches with `wantsDocument(r)`: `QUERY` is never a full document; otherwise treat `Sec-Fetch-Dest == "" || Sec-Fetch-Dest == "document"` as a full document.
- Only wrap modal forms in `<lariv-modal>` on `GET` when `!wantsDocument(r)`. A failed `POST` (`422`) replaces the form in place inside the existing modal and must not wrap it in a second `<lariv-modal>`.
- Redirect successful form submissions with `http.StatusSeeOther` (`303`). `fetchFragment` and `postFragment` in `lariv-runtime.js` follow redirects via `location.assign`.
- If the plugin appears on the dashboard launchpad, register a `dashboard.AppTile` under `"dashboard", "apps", tile.Key` with `Route` set from `httplib.Key(...)` after mounting routes.

## Step 6: Rendering, templates, and web components

- **Document shell & `<head>` script injection**:
  - Place `@webcomponents.Slot()` inside `<head>`: `<head><meta charset="utf-8"><title>...</title>@webcomponents.Slot()</head>`.
  - Use `<lariv-layout-topbar>` (which injects the global `html, body` reset CSS) with `<div slot="topbar" style="display: flex; align-items: center; gap: 0.5rem;">@webcomponents.TopbarButtons(app) @Child(app, ctx, "lariv.users.topbar")</div>`, and `<lariv-layout-sidebar slot="main">` (`sidebar`, `crumbs`, `main` slots). Use `<lariv-layout-card>` for standalone auth/card pages.
  - Render full pages through `webcomponents.Document(app, reg, page)`. It injects `<script type="application/json" data-lariv-routes>` and `<script type="module">` tags for every used custom element into `<head>` (at `Slot()` if inside `<head>`, otherwise before `</head>`, or prepended at byte 0 if there is no `<head>`/`<html>`). Duplicate `Slot()` markers fail with `*SlotError`.
  - **Wrap dynamically fetched partial, modal, and picker fragments in `webcomponents.Document(app, reg, ...)` too**, without `@webcomponents.Slot()`. `fragmentFromResponse` in `lariv-runtime.js` loads `<script>` tags from both `doc.head` and `doc.body` when inserting fragments.
  - Every custom element in the rendered HTML must be registered in `web_components`, or rendering fails with `*NotFoundError`.
- **Fragment registration**:
  - Name fragments `"lariv.<name>.<frag>"` and register them with `httplib.Register`.
  - Prefer the two-fragment pattern (`lariv.<name>.document` + `lariv.<name>.body` reading a `fragments.Page` from context, as in `filesystem`) unless other plugins need to embed individual sub-fragments by name (as in `users` with `lariv.users.topbar`).
  - Serve `200` responses by attaching the app with `httplib.ContextWithApp` and delegating to `httplib.HTMLFragHandler(name)`. Render non-`200` statuses (`422`, `401`, `403`, `404`) directly so status codes and validation errors reach the client intact.
  - Embed child fragments by name with a `Child(app, ctx, name)` helper, as in [plugins/dashboard/lib/fragments/child.go](plugins/dashboard/lib/fragments/child.go).
- **Tables, search, and UI conventions**:
  - Reuse existing components from `web_components` (`lariv-layout-*`, `lariv-container-*`, `lariv-detail*`, `lariv-table*`, `lariv-selection*`, `lariv-action-menu`, `lariv-button-*`, `lariv-field-*`, `lariv-input-*`, `lariv-label-*`, `lariv-breadcrumbs*`, `lariv-sidebar-menu*`, `lariv-modal`, `lariv-icon`, `lariv-theme-toggle`), `lariv_codemirror` (`lariv-codemirror-singleline`, `lariv-input-code-textarea`), and `lariv_typst` (`lariv-typst`).
  - Wrap listing tables in `<lariv-form method="QUERY" action={ ... }>` + `<lariv-table views="Grid,list" view="list" storage-key="<unique-key>">`. **Always set a distinct `storage-key`** on every `<lariv-table>` (e.g. `"filesystem-list"`, `"filesystem-picker"`) so view mode and hidden columns persist per table in `localStorage`.
  - Include `<lariv-table-enabled-columns slot="actions">` (column checkboxes with `data-column="N"` + `<button type="button" data-reset>Reset</button>`), `<lariv-codemirror-singleline slot="search" name="q" language="lucene" schema={ v.Schema } value={ v.Query }>`, and `<lariv-table-pagination slot="pagination">`.
  - **Role fields**: render a read-only `<lariv-input-select>` populated from `users.Roles(app)` (never free-text `<lariv-input-text>`), and validate submitted role names server-side against the catalog.
  - **Detail pages**: render foreign-key links with `<lariv-field-link label="..." href={ ... }>` (which links `[part="body"]`, keeping the label muted), falling back to `<lariv-field-text>` when no URL is available. Render permissions in plain English (e.g. `Permissions.Describe()`), not Unix `rwx` masks.
  - **Grouped permission/action forms**: group checkboxes under `<lariv-label-newline title="...">` subheadings, and expose secondary submit actions (such as recursive apply) as separate `<lariv-button-submit name="..." value="1" variant="outline">` buttons (handled via `lariv-form.submitWith(submitter)`).
  - **Hierarchical pickers**: give picker tables feature parity with regular listing tables — nested folder navigation (`data-lariv-reload`), breadcrumbs, an **Up** button (`up-href` walking ancestors to the nearest accessible parent), Lucene `QUERY` search scoped to the current folder, `<lariv-table-enabled-columns>`, Grid/List switcher with a separate `storage-key`, pagination, in-picker create (`?picker=1`), `exclude`, and `multi=1`.
- **Plugin-owned JavaScript**:
  - Put `.js` files in `lib/js/`, embed with `//go:embed js/*`, and call `webcomponents.Register` in the `Provide` phase (tag must contain a hyphen). Relative ES imports like `./lariv-icon.js` or `./lariv-runtime.js` resolve through `/web-components/{name}`.
- **CSS & layout notes**:
  - A component's internal fixed sizes cannot be stretched from outside. For tiles, use plain links styled by the grid component.
  - Block wrappers stack their children; use a flex wrapper in slots like `topbar`.
  - Cap width on the component host itself, not on an outer wrapper.

## Step 7: Templ

- Put `.templ` files in `lib/fragments/`, with view structs in `view.go` and `//go:generate templ generate` in `lib/fragments/generate.go`.
- Run `/home/sandy/go/bin/templ generate -path plugins/<name>/lib/fragments` (or `go generate ./plugins/<name>/...`). The templ version must match `go.mod`, which is `v0.3.1118`.
- Commit the generated `*_templ.go` files next to their sources.

## Step 8: Tests

- Write non-DB unit, handler, and markup tests (`lib/*_test.go` and `lib/fragments/*_test.go`) with a `newTestApp(t)` helper (see [plugins/filesystem/lib/helpers_test.go](plugins/filesystem/lib/helpers_test.go)). It seeds `routes`, `html_frags`, `migrations`, `config`, `dashboard.apps`, `web_components`, `webcomponents.RegisterEmbedded`, `webcomponents.RegisterRoutes`, any needed UI component plugins (such as `codemirror`), stub `users.guards.auth` / `users.current_user` / `lariv.users.topbar`, stub external routes (`users.select`, `users.user`), and then calls `RegisterComponents`, `SeedExtensions`, and `Install`.
- Write Postgres integration tests (`db_test.go`, `handlers_db_test.go`) gated on an environment variable such as `<PLUGIN>_TEST_DSN` (`t.Skipf` when unset) that recreate throwaway schemas and run the plugin's `Up` migrations.
- Cover: authorization and visibility filtering, same-key overwrite and extension ordering, route resolution and guards, `GET` vs `QUERY` vs `POST` `422` (verifying no double `<lariv-modal>`), scoped subtree search, role catalog validation, and rendered markup (expected custom elements, `storage-key`, scripts in `<head>`, and no `<svg>`).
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
- **Double `<lariv-modal>` on `422`**: wrap modal forms in `<lariv-modal>` only on `GET` when `!wantsDocument(r)`, never on `POST` error re-renders.
- **Table `localStorage` collisions**: every `<lariv-table>` needs a unique `storage-key` (separate keys for main listing and picker tables).
- **`pgx` and per-plugin `search_path`**: run one SQL statement per `tx.Exec`, and schema-qualify `public.*` extensions/types/functions and cross-schema foreign keys inside migrations.
- **`LuceneExclude` discipline**: exclude secret or internal columns (`password`, `password_salt`, `file_path`, `size_bytes`) and verify exact field spellings so `LuceneSchema()` does not fail with `ErrUnknownLuceneExclude`.
- **Scoped subtree search**: searching inside a directory must filter `path <@ $N::public.ltree AND path <> $N::public.ltree` so neither sibling trees nor the directory itself match.
- **Role and permission UX**: use catalog-backed `<lariv-input-select>` + server validation instead of free-text role inputs; group permission checkboxes under `<lariv-label-newline>`; use separate `<lariv-button-submit name="..." value="1">` buttons for recursive actions; render owner foreign keys with `<lariv-field-link>` and human-readable permission text via `Describe()`.
- **Layout & ordering**: fixed-height components cannot be resized from outside (use plain links for grid tiles); block wrappers stack children (use flex in topbar); cap width on the component host; `<lariv-layout-topbar>` owns the `html, body` page reset; plugins writing into another plugin's bus keys must depend on it in `Dependencies`.

## Flow of the phases

```mermaid
flowchart LR
  Provide["Provide: seed bus maps & register JS components"] --> Register["Register: lib.Install (config, models, migrations, routes, fragments, tiles, commands)"]
  Register --> Run["Run: config.toml decode, DB connect, migrations, serve"]
  Run --> Serve["Serve: lazy init, resolve route names & bus guards, inject scripts in head"]
```
