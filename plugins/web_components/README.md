# `lariv.web_components`

`lariv.web_components` (`v0.0.1`, fingerprint `d9e07f18-cbd7-4018-88a7-45b66b7ff49c`) embeds and serves Lariv's custom-element JavaScript modules (112 embedded `.js` files), Tabler outline SVG icons, and MapLibre GL JS assets, and injects document `<head>` data blocks and runtime scripts via `Slot`. It also provides Go helpers for head nodes, topbar buttons, table columns, pagination, foreign-key pickers, many-to-many selected-lines tables, and `<lariv-chat>` WebSocket backends.

## Lifecycle & Dependencies

Plugin dependencies: `lariv.config`, `lariv.html_template`, and `lariv.http_server`.

```mermaid
flowchart LR
    subgraph Build["Build time (go generate)"]
        direction LR
        P["web/packages.json + pkg.lock"] --> B["cmd/bundle"]
        A["web/assets.json (optional)"] --> B
        S["web/src/*.js"] --> B
        B --> J["lib/js/*.js (embedded)"]
    end

    subgraph Runtime["Runtime phases"]
        direction LR
        PR["lariv.web_components.provide"] --> RR["lariv.web_components.register_route"]
        CP["lariv.config.provide"] --> RC["lariv.web_components.register_config"]
        HR["http_server provide_routes"] --> RR
        HF["http_server provide_html_frags"] --> RR
    end

    subgraph Serve["HTTP & Document Rendering"]
        direction LR
        RR --> R1["GET /web-components/{name}"]
        RR --> R2["GET /web-components/icons/{name}"]
        RR --> R3["GET /web-components/maplibre/{name}"]
        J --> PR
        PR --> SL["lib.Slot() in head"]
    end
```

- `lariv.web_components.provide` (`1f538ced-2f90-4a63-a319-2fb66b427480`): seeds `web_components`, `topbar_buttons`, and `head_nodes`, then calls `RegisterEmbedded(app)` (which pins import-aware SHA-256 versions). `End` deletes `web_components` only.
- `lariv.web_components.register_route` (`f950e033-6a76-45d5-a6f8-bb346e3d9852`): depends on `ProvideWebComponentsPhaseMeta`, `httpserverlib.ProvideRoutesPhaseMeta`, and `httpserverlib.ProvideHTMLFragsPhaseMeta`; mounts the three routes via `RegisterRoutes`.
- `lariv.web_components.register_config` (`a2f39d6e-3e72-4f9b-8c1a-45e6a9c4b112`): depends on `configlib.ProvideConfigPhaseMeta`; installs `&Config{}` at `("config", "web_components")` for `[web_components]` in `config.toml` (requires valid ISO 3166-1 alpha-2 `defaultCountry`).

## Bus Keys

| Key path on `*core.App` | Go type | R/W | Stage / Notes |
| --- | --- | --- | --- |
| `web_components` | `*map[string]Component` | R/W | Seeded in `Provide.Begin`, deleted in `Provide.End`; read by `FromApp`, `Slot`, `Handler`, `versionsScript` |
| `head_nodes` (`HeadNodesKey`) | `*map[string]HeadNode` | R/W | Seeded empty in `Provide.Begin`; survives `Provide.End`; populated by plugins via `AddHeadNode` |
| `topbar_buttons` (`TopbarButtonsKey`) | `*map[string]TopbarButton` | R/W | Seeded empty in `Provide.Begin`; survives `Provide.End`; populated by plugins via `AddTopbarButton` |
| `config.web_components` | `*Config` | R/W | Set to `&Config{}` in `RegisterConfigPhase.Begin`; read by `configScript` for `data-lariv-config` |
| `routes` | `*map[string]core.AppGetter[httplib.Route]` | R/W | Mounted via `httplib.Mount` under owner `"web_components"` (`"component"`, `"icon"`, `"maplibre"`) |
| `html_fragments` | via `httplib.FromApp` | R | Read by `RenderHeadNodes` and `RenderTopbarButtons` |

## Surface Area

### HTTP Routes (owner `"web_components"`)

| Route name | Method & Pattern | Handler | Caching |
| --- | --- | --- | --- |
| `component` | `GET /web-components/{name}` | `Handler(reg)` | Matching `?v=`: `public, max-age=31536000, immutable` + `If-None-Match` (`304`); missing `?v=`: `no-cache`; mismatched `?v=`: `404` |
| `icon` | `GET /web-components/icons/{name}` | `IconHandler()` | `no-cache` + ETag / `If-None-Match` (`304`); `image/svg+xml; charset=utf-8` |
| `maplibre` | `GET /web-components/maplibre/{name}` | `MaplibreHandler()` | Matching `?v=MaplibreVersion()`: `immutable`; otherwise `no-cache` + ETag / `If-None-Match` (`304`) |

### Component Registry & Document Slot

- `Component`, `Registry`, `Register(app, c)`, `FromApp(app)`, `ScriptPath(app, c)`
- `RegisterEmbedded(app)`, `RepinVersions(app)`
- `Handler(reg)` (rewrites relative `./*.js` imports to versioned URLs)
- `Slot()` renders: registered `head_nodes`, `<script type="application/json" data-lariv-routes>`, `data-lariv-versions`, `data-lariv-config`, and `<script type="module" src="...">` for `lariv-runtime` (forwarding `templ.GetNonce(ctx)` when set). No-op when `ctx` has no `*core.App`.

### Server-Side UI & Protocol Helpers

- **Head & Topbar**: `HeadNodesKey`, `HeadNode`, `SeedHeadNodes`, `AddHeadNode`, `RenderHeadNodes`; `TopbarButtonsKey`, `TopbarButton`, `SeedTopbarButtons`, `AddTopbarButton`, `TopbarButtons`, `RenderTopbarButtons`.
- **Icons & MapLibre**: `IconSVG`, `IconHandler` (Tabler outline via `github.com/dimmerz92/go-icons/tabler-outline`); `MaplibreVersion`, `MaplibreHandler` (embeds `maplibre-gl.mjs`, `maplibre-gl-worker.mjs`, `maplibre-gl.css`).
- **Columns**: `ColumnSpec`, `ColumnOption`, `DefaultColumns`, `ParseColumns`.
- **Pagination**: `PageSizeChoices` (`{12, 25, 50, 100}`), `PageWindow`, `PageURL`, `Pagination`, `PaginationFor`, `ParsePageSize`, `ParsePage`, `PageCount`, `PageSizeText`, `PageSizeHref`.
- **Foreign-key pickers**: `SanitizeForID`, `ForID`, `QueryName`, `PrefilledName`, `AppendQuery`, `PickerBase`, `WithFor`, `RespondFkeyCreated`, `RespondFkeyCreatedRequest`, `FinishFkeyOrRedirect`.
- **Many-to-many selected lines**: `SelectedColumn`, `SelectedRow`, `SelectedLinesQuery`, `SelectedLinesView`, `SelectedLinesValues`, `ParseSelectedLines`, `ParseSelectedLinesValues`, `SelectedLinesTable`, `WriteSelectedLines` (supports `QUERY`/form-encoded body up to 4 MiB, max 10,000 IDs).
- **Chat WebSocket**: `Chat`, `ChatMessage`, `ChatInput`, `ChatAttachment`, `ChatToolCall`, `ChatToolResult`, `ChatHITLRequest`, `ChatHITLResolved`, `ChatContextUsage`, `ParseChatInput`, `ChatWSHandler`.
- **Config**: `Config` (`DefaultCountry`, `LightColor`, `DarkColor`, `AccentColor`, `LightPriorityIncrement`, `DarkPriorityIncrement`, plus nested `Danger`, `Success`, and `Selection` `ColorScaleConfig` tables and optional `Texture` `TextureConfig` table), `(*Config).Validate()`, `(*Config).ResolvedTheme()`, `(*Config).ResolvedTexture()`, `ParseOKLab(raw)`.

### `cmd/bundle` Build Tool

Standalone Go module under `cmd/bundle/` invoked by `go:generate` in [lib/generate.go](./lib/generate.go):

```text
go run -C ../cmd/bundle . -root ../.. -entry web/src/lariv-phone.js=lib/js/lariv-phone.js
```

| Flag | Purpose |
| --- | --- |
| `-root string` | Plugin directory containing `web/` (required) |
| `-entry <src>=<out>` | Repeatable esbuild ES2022 browser ESM entry (`web/src/...` -> plugin path; minified, tree-shaken, drops `console`/`debugger`) |
| `-copy <src>=<out>` | Repeatable copy from `web/vendor/node_modules/<src>` to `<out>` (for binaries such as WASM) |
| `-shared` | Externalize `@codemirror/{autocomplete,commands,language,lint,state,view}` and `@lezer/{common,highlight,lr}` to `./lariv-input-code-textarea.js` |
| `-brotli` | Brotli-compress every `-copy` output at `brotli.BestCompression` with `LGWin: 24` |

Workflow: reads exact dependency versions/overrides from `web/packages.json`, resolves transitive closure against `web/pkg.lock` and npm registry, verifies `sha512-` SRI integrity, unpacks into `web/vendor/node_modules`, fetches any HTTPS + SHA-256-pinned files in `web/assets.json`, runs `-copy`, then bundles `-entry`.

## Examples

All snippets below have verified, runnable counterparts in [lib/example_test.go](./lib/example_test.go).

### 1. Registering components and repinning versions

```go
app := &core.App{}
app.SetItem(&map[string]webcomponents.Component{}, "web_components")
app.SetItem(&map[string]core.AppGetter[httplib.Route]{}, "routes")

_ = webcomponents.RegisterRoutes(app)
_ = webcomponents.Register(app, webcomponents.Component{
	Tag:    "dep-el",
	Source: `export const label = "ok";`,
})
_ = webcomponents.Register(app, webcomponents.Component{
	Tag:    "user-card",
	Source: `import { label } from "./dep-el.js"; export const v = label;`,
})
// Re-hash components so user-card's version covers dep-el's version.
_ = webcomponents.RepinVersions(app)

reg, _ := webcomponents.FromApp(app)
path, _ := webcomponents.ScriptPath(app, reg["user-card"])
fmt.Println("has version:", strings.Contains(path, "?v="+reg["user-card"].Version))
fmt.Println("path prefix:", strings.HasPrefix(path, "/web-components/user-card.js?v="))
```

Output:

```text
has version: true
path prefix: true
```

### 2. Serving components with import rewriting and cache headers

```go
mux := http.NewServeMux()
mux.Handle("GET /web-components/{name}", webcomponents.Handler(reg))

req := httptest.NewRequest(http.MethodGet, "/web-components/app-el.js?v="+reg["app-el"].Version, nil)
rec := httptest.NewRecorder()
mux.ServeHTTP(rec, req)
fmt.Println("status:", rec.Code)
fmt.Println("cache:", rec.Header().Get("Cache-Control"))
fmt.Println("rewritten:", strings.Contains(rec.Body.String(), "./dep-el.js?v="+reg["dep-el"].Version))

reqBad := httptest.NewRequest(http.MethodGet, "/web-components/app-el.js?v=stale", nil)
recBad := httptest.NewRecorder()
mux.ServeHTTP(recBad, reqBad)
fmt.Println("stale status:", recBad.Code)

reqNoV := httptest.NewRequest(http.MethodGet, "/web-components/app-el.js", nil)
recNoV := httptest.NewRecorder()
mux.ServeHTTP(recNoV, reqNoV)
fmt.Println("unversioned cache:", recNoV.Header().Get("Cache-Control"))
```

Output:

```text
status: 200
cache: public, max-age=31536000, immutable
rewritten: true
stale status: 404
unversioned cache: no-cache
```

### 3. Parsing selectable table columns

```go
specs := []webcomponents.ColumnSpec{
	{Key: "name", Label: "Name", Default: true},
	{Key: "email", Label: "Email", Default: true},
	{Key: "notes", Label: "Notes"},
}
fmt.Println("defaults:", webcomponents.DefaultColumns(specs))
_, enabled, encoded := webcomponents.ParseColumns("name,email", specs)
fmt.Println("default match encoded:", fmt.Sprintf("%q", encoded), "notes:", enabled["notes"])
_, enabled, encoded = webcomponents.ParseColumns("name,notes", specs)
fmt.Println("custom encoded:", encoded, "email:", enabled["email"], "notes:", enabled["notes"])
```

Output:

```text
defaults: name,email
default match encoded: "" notes: false
custom encoded: name,notes email: false notes: true
```

### 4. Pagination window and page-size normalization

```go
fmt.Println("window 1/10:", webcomponents.PageWindow(1, 10))
fmt.Println("window 5/10:", webcomponents.PageWindow(5, 10))
fmt.Println("pages:", webcomponents.PageCount(50, 12))
fmt.Println("page size fallback:", webcomponents.ParsePageSize("999"))
```

Output:

```text
window 1/10: [1 2 3 4 5 0 10]
window 5/10: [1 0 4 5 6 0 10]
pages: 5
page size fallback: 12
```

### 5. Parsing selected-lines queries

```go
cols := []webcomponents.SelectedColumn{
	{Key: "name", Label: "Name", Sortable: true},
	{Key: "code", Label: "Code", Sortable: false},
}
vals := url.Values{
	"ids":       {"10,20", "10", "abc", "30"},
	"sort":      {"-name"},
	"page":      {"2"},
	"page_size": {"25"},
	"for":       {"picker-1"},
}
q := webcomponents.ParseSelectedLinesValues(vals, cols)
key, desc := q.SortColumn()
fmt.Println("ids:", q.Int64IDs(), "sort:", key, desc, "page:", q.Page, "size:", q.PageSize, "for:", q.For)
bad := webcomponents.ParseSelectedLinesValues(url.Values{"sort": {"code"}}, cols)
fmt.Println("dropped sort:", fmt.Sprintf("%q", bad.Sort))
```

Output:

```text
ids: [10 20 30] sort: name true page: 2 size: 25 for: picker-1
dropped sort: ""
```

## Key Design Decisions

- **Relative import rewriting & transitive version pinning**: Pages load each module as `tag.js?v=<hash>`. An unversioned relative import (`./dep.js`) would be treated by browsers as a second ES module and call `customElements.define` twice. `Handler` rewrites unversioned `./[a-z0-9-]+.js` specifiers with `?v=<dep.Version>` (skipping specifiers already followed by `?`), and `pinVersions` hashes each rewritten body so changing a dependency invalidates every importer's URL.
- **Always call `RepinVersions` after late registration**: `Register` sets `Version` to the raw SHA-256 of `Source`. Call `RepinVersions(app)` after registering components outside `RegisterEmbedded` (e.g. from another plugin's `Register` phase).
- **Teardown asymmetry**: `ProvideWebComponentsPhase.End` deletes `"web_components"` from `*core.App`, while `head_nodes` and `topbar_buttons` sit at top-level bus keys and remain intact across teardown.
- **Caching & ETag asymmetry**: `Handler` returns `304 Not Modified` on `If-None-Match` only when `?v=` matches `c.Version`; unversioned requests serve with `Cache-Control: no-cache` and do not short-circuit on `If-None-Match`. `MaplibreHandler` and `IconHandler` honor `If-None-Match` for all `GET`/`HEAD` requests.
- **MapLibre co-located route**: MapLibre loads `./maplibre-gl-worker.mjs` relative to `maplibre-gl.mjs` using its own version string, so all three assets share `/web-components/maplibre/{name}` and unmatched `?v=` requests revalidate via ETag instead of returning `404`.
- **`cmd/bundle` import guard & brotli idempotency**: `bundleEntry` fails if an esbuild bundle emits any `./[a-z0-9-]+.js` relative import (other than `sharedModule` under `-shared`) because `Handler` would rewrite it. With `-brotli`, `copyVendored` decompresses existing outputs to compare raw bytes before rewriting.
- **`cmd/bundle` tarball safety**: `untarPackage` strips the single top-level npm directory, rejects path traversal (`..`, absolute paths), and allows only regular files and directories (no symlinks). Package resolution requires exact versions in `web/packages.json` and `sha512-` SRI hashes from the registry.
- **Unbounded icon cache & permissive WS origin**: `IconSVG` caches rendered SVGs in memory indefinitely. `ChatWSHandler` sets `CheckOrigin` to return `true`; enforce origin checks in host middleware where needed.
- **Safe JSON data blocks**: `routesScript`, `versionsScript`, and `configScript` use `encoding/json.Marshal`, which escapes `<`, `>`, and `&` so embedded `<script type="application/json">` blocks cannot close early.
- **Client-side OKLab priority-based theming (NO hardcoded colors)**: `configScript` sends only the 4 base scale configs (`color`, `danger`, `success`, `selection`) in `data-lariv-config`. `lariv-theme.js` evaluates every `--lariv-<role>-<p>` color client-side in OKLab space (moving from `lightColor` toward `accentColor` in `lightPriorityIncrement`% steps in light mode, and from `darkColor` toward `accentColor` in `darkPriorityIncrement`% steps in dark mode, clamped to `100%`). Text color `--lariv-<role>-<p>-text` is strictly `#000000` or `#ffffff` chosen by WCAG relative luminance contrast; emphasize text via typography (`font-size`, `font-weight`, `font-style`, `text-decoration`). Hardcoded colors and `:host-context([data-theme="dark"])` are forbidden — see [AGENTS.md](../../AGENTS.md) and `TestNoHardcodedColorsInCoreWebComponents`.
- **Picker state preservation & column defaults**: `PickerBase` forwards `for`, `multi`, `exclude`, `group`, `leaf`, `journal_id`, and `job_id` onto pager URLs so page 2+ reports selections back to the opening widget. `ParseColumns` and `DefaultColumns` return `""` when the enabled set matches the default set to keep URLs clean.
