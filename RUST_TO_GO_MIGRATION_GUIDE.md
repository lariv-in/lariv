# Rust to Go plugin migration guide

This guide covers porting a Rust plugin from `../lariv-rs/plugins/<name>` into the Go project at `plugins/<name>/`. It is built around the `core.App` bus and minimal cross-plugin coupling. It does not use the Rust capability and HList model.

Use the dashboard port as the reference: [plugins/dashboard](plugins/dashboard) and [plugins/users](plugins/users).

## Ground rules

- Cross-plugin imports follow the [Dependency rule](#dependency-rule). Types from another feature plugin are fine. Functions and variables from one are not. Other feature plugins are reached through `core.App` bus keys, route names (`"GET /path"`), and html fragment names.
- Infrastructure plugins (`http_server`, `web_components`, `pgdb`, `migration`, `commands`, `config`) and `core` may be imported for their functions and types.
- A type shared by two feature plugins lives in the owning plugin's `lib` package. The other plugin imports that package for the type only. Example: `AppTile` lives in [plugins/dashboard/lib/apps.go](plugins/dashboard/lib/apps.go), and [plugins/users/lib/app_tile.go](plugins/users/lib/app_tile.go) imports it so it can write a tile.
- Never write inline SVG. Icons are `<lariv-icon name="...">`.
- Never hardcode a URL in a tile or a template. Reference routes by name and resolve the path at request time.
- Don't touch `go_deployments/`, the `.so` plugin builds, or the legacy `deployments/` tree.
- Don't commit unless asked. `ds/` is already untracked and is not yours.
- Ask before dropping any Rust feature. Record every drop as a scope decision in the plan.

## Dependency rule

- Types from another feature plugin: allowed. Constants count as types.
- Functions and variables from another feature plugin: forbidden. Use the bus (`core.App`) instead.
- Infrastructure plugins (`http_server`, `web_components`, `pgdb`, `migration`, `commands`, `config`) and `core`: exempt.

### Dependency check

Run this from the Go project root, with `<feature>` replaced by the plugin name:

```bash
grep -rn '"github.com/lariv-in/lariv/plugins/' plugins/<feature>/ | grep -v -E '"github.com/lariv-in/lariv/plugins/(<feature>|http_server|web_components|pgdb|migration|commands|config)/'
```

The pattern matches only quoted import paths. It skips `Url:` metadata strings and self-imports. Every line it prints must be a type-only import, such as `dashboard.AppTile`. Check each by hand. Any function or variable use is a violation, and you must move it onto the bus. Run this before reporting back in Step 10.

## Step 1: Read the Rust plugin and inventory it

- Read `lib.rs`, `handlers.rs`, `routes.rs`, `templates.rs`, `state.rs`, and any `apps.rs` or `slots` files in `../lariv-rs/plugins/<name>/src/`.
- Make a list of routes (method, path, guard), templates, slots, state, and capabilities consumed.
- Grep for `lariv_plugin_` and `lariv_core::` to find every cross-plugin reference. Each one becomes a bus key, a route name, or a shared type.
- Decide keep, drop, or defer for each item. Ask the user about anything you want to drop.

## Step 2: Translate Rust concepts to Go

- `define_plugin_install!` steps: `provide.go` seeds the bus maps, and `register.go` calls `lib.Install(app)`.
- Capabilities (`Cap<T>`, `CapStore`): a bus key read with `app.GetItem[T]` and written with `app.SetItem`.
- `define_plugin_routes!`: a `registerRoute` helper that writes an `httplib.Route` getter into the `routes` map.
- Maud templates: templ files in `lib/fragments/*.templ`.
- Slots and topbar hooks: named html fragments registered with `httplib.Register`.
- Rust state structs: drop them. Data lives on the bus. Only add a `pgdb.Model` if the plugin owns a table.
- Rust `RequireAuth` and `OptionalAuth` from another plugin: that plugin publishes the guard on the bus, and you fetch it by key.

## Step 3: Scaffold the plugin

- Generate the fingerprint with `uuidgen -r`. It must be a v4 UUID.
- Write `plugins/<name>/main.go` with `GetPlugin()`. Set `Name: "lariv.<name>"`, `Version: "v0.0.1"`, `CompilerVersion: runtime.Version()`, the fingerprint, and `Url: "https://github.com/lariv-in/lariv/plugins/<name>"`.
- Copy each dependency's `PluginMeta` exactly from that plugin's own `main.go`. `ValidatePlugins` compares the whole struct, including Url and CompilerVersion. Any plugin that writes into another plugin's bus keys must list it as a dependency, so the topological sort orders them.
- Write `provide.go`: seed your bus maps in `Begin`, and delete your top-level key in `End`.
- Write `register.go`: call `lib.Install(app)` in `Begin`.

## Step 4: Define the bus contract

- Use the plugin name as the bus namespace, for example `"dashboard"`.
- Collections are `map[string]any`, seeded as `&map[string]any{}`. Writes use `app.SetItem(value, "ns", "coll", key)`, which is idempotent on the same key.
- `GetItem[T]` must match the stored type exactly. Guard values are stored with the unnamed type `func(*core.App, http.Handler) http.Handler`, not a named type.
- Document every key you publish in a comment block in `lib/bus.go`.

## Step 5: Routes

- The route key is `httplib.Route{Method, Path}.String()`, which gives `"GET /path"`.
- Register each route in `lib/routes.go` with a getter of type `core.AppGetter[httplib.Route]`.
- Fetch guards from the bus inside the getter, not at install time, so the order of plugins does not matter.
- Use `"/{$}"` for the exact root. Plain `"/"` would catch every unknown URL.
- To link to another route, resolve `routes[name](app).Path` at request time.

## Step 6: Rendering

- Name fragments `"lariv.<name>.<frag>"` and register them with `httplib.Register`.
- Serve a fragment by putting the app in the context with `httplib.ContextWithApp`, then calling `httplib.HTMLFragHandler(name)`.
- Full pages go through `webcomponents.Document(reg, page)`. The page must include `webcomponents.Slot()`.
- Every custom element in the rendered HTML must be registered in the web_components registry, or the page fails with "web components not registered".
- Embed a child fragment by name with a `Child(app, ctx, name)` helper, as in [plugins/dashboard/lib/fragments/child.go](plugins/dashboard/lib/fragments/child.go).
- For plugin-owned JavaScript, put the file in `lib/js/`, embed it with `//go:embed`, and call `webcomponents.Register` in the Register phase. The tag needs a hyphen.
- Reuse existing components before writing new ones: `lariv-button-link`, `lariv-layout-topbar`, `lariv-icon`, and `lariv-theme-toggle`.
- A component's internal fixed sizes cannot be stretched from outside. For tiles, use plain links styled by the grid component.
- Block wrappers stack their children. Make a wrapper flex when you need a row.

## Step 7: Templ

- Put templ files in `lib/fragments/`, with view structs in `view.go`.
- Run `/home/sandy/go/bin/templ generate` inside that directory. The version must match `go.mod`, which is `v0.3.1118`.
- Commit the generated `*_templ.go` files next to their sources.

## Step 8: Tests

- Write `lib/*_test.go` with a `newTestApp` helper. It builds the bus the way the provide phase and the other plugins would: routes map, html_frags, web_components, the seeded catalog, and stub guard and role functions. It then calls `webcomponents.RegisterEmbedded` and `Install`.
- Keep helpers in the test file: `addRoute`, `handlerFor`, and `doRequest`.
- Cover these cases: filtering, same-key overwrite, route resolution, guard redirects, rendered markup containing the expected tags, and no `<svg>`.
- Never import another plugin's `lib` package in tests. Stub its bus entries instead.

## Step 9: Verify

- Run `gofmt -l plugins/<name>`.
- Run `go vet ./plugins/<name>/lib/...`.
- Run `go test ./plugins/<name>/lib/`.
- `go build` on the plugin's `package main` fails with "function main is undeclared". That is expected, so vet the `lib` package instead.
- Run the [Dependency check](#dependency-check).
- If you touched another plugin, run its tests too. `TestListQueryLuceneFilter` in users already fails and is unrelated.

## Step 10: Report back

- List the files added and changed, the bus keys published, the Rust features dropped, the icon names that still need checking against Tabler, and whether the page was checked in a browser.

## Pitfalls seen in the dashboard port

- A tile built from a component with a fixed internal height cannot be resized from outside. Use plain links.
- A block wrapper stacks its children. The topbar needed a flex wrapper.
- Use a component for buttons. A raw `<a>` for a topbar button was wrong.
- Cap width on the component host, not on a wrapper outside it.
- A plugin that writes into another plugin's keys must depend on it, or the ordering breaks.
- Calling a function or reading a variable from another feature plugin breaks the Dependency rule. Move the value onto the bus.

## Flow of the phases

- Provide seeds the bus. Register installs routes, fragments, and bus entries. Other plugins then add their tiles to the bus. At request time routes resolve their names, and guards come from the bus.

```mermaid
flowchart LR
  Provide["Provide: seed bus maps"] --> Register["Register: lib.Install"]
  Register --> Others["Other plugins: write tiles and routes to bus"]
  Register --> Serve["Serve: resolve route names, fetch guards from bus"]
```
