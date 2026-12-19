# `lariv.milkdown`

`lariv.milkdown` (`v0.0.1`, fingerprint `c63aabad-1581-46fa-8e4e-c484b49c9bf1`) embeds and serves the `<lariv-milkdown>` and `<lariv-milkdown-crepe>` rich-text Markdown editor custom elements along with their shadow-DOM stylesheets under `GET /milkdown/{file...}`.

## Lifecycle & Dependencies

Plugin dependencies: `lariv.web_components` (`d9e07f18-cbd7-4018-88a7-45b66b7ff49c`) and `lariv.http_server` (`13d02b15-5b90-45f4-9530-8531cd408486`).

```mermaid
flowchart LR
    subgraph Build["Build time (go generate)"]
        direction LR
        P["web/packages.json + pkg.lock"] --> B["web_components/cmd/bundle"]
        S["web/src/*.js, crepe.css"] --> B
        B --> E["lib/js/*.js + lib/css/*.css (embedded)"]
    end

    subgraph Register["Register phases"]
        direction LR
        HR["http_server provide_routes"] --> RR["lariv.milkdown.register_route"]
        HF["http_server provide_html_frags"] --> RR
        WC["web_components provide"] --> RR
        RR --> RC["lariv.milkdown.register_component"]
        WC --> RC
    end

    subgraph Serve["Runtime"]
        direction LR
        E --> RR
        RR --> R1["GET /milkdown/{file...}"]
        RC --> C1["web_components: lariv-milkdown, lariv-milkdown-crepe"]
    end
```

- `lariv.milkdown.register_route` (`8d2436bb-b46b-4cff-bbf7-18cbd75db767`): depends on `httpserverlib.ProvideRoutesPhaseMeta`, `httpserverlib.ProvideHTMLFragsPhaseMeta`, and `webcomponentslib.ProvideWebComponentsPhaseMeta`; mounts `GET /milkdown/{file...}` via `RegisterRoutes`.
- `lariv.milkdown.register_component` (`1805557d-6ac0-451a-aefd-a550c88c0da1`): depends on `RegisterMilkdownRoutePhaseMeta` and `webcomponentslib.ProvideWebComponentsPhaseMeta`; injects cache-busted CSS URLs into both JS bundles and registers `Tag` and `CrepeTag` with `lariv.web_components`.

## Bus Keys

| Key path on `*core.App` | Go type | R/W | Stage / Notes |
| --- | --- | --- | --- |
| `routes` | `*map[string]core.AppGetter[httplib.Route]` | R/W | Mounted via `httplib.Mount` under owner `"lariv_milkdown"`, name `"asset"` (`GET /milkdown/{file...}`) |
| `route_keys.lariv_milkdown.asset` | `string` | W | Reverse-lookup route key written by `httplib.Mount` and resolved by `httplib.Path` when building CSS URLs |
| `web_components` | `*map[string]webcomponents.Component` | W | Populated with `"lariv-milkdown"` and `"lariv-milkdown-crepe"` in `RegisterMilkdownComponentPhase.Begin` |

`lariv.milkdown` owns no top-level bus namespace of its own.

## Surface Area

### HTTP Route

| Owner / Name | Method & Pattern | Handler | Caching |
| --- | --- | --- | --- |
| `lariv_milkdown` / `asset` | `GET /milkdown/{file...}` | `AssetHandler()` | Matching `?v=`: `public, max-age=31536000, immutable`; missing `?v=`: `no-cache`; stale `?v=`: `404`; `ETag` / `If-None-Match` (`304`), `HEAD`, and `Range` via `http.ServeContent` |

### Custom Elements & Embedded Assets

- `Tag` (`"lariv-milkdown"`): Milkdown 7.24.0 editor bundle (`lib/js/lariv-milkdown.js`) injecting CSS in load order:
  1. `css/prosemirror.css`
  2. `css/tables.css`
  3. `css/theme-nord.css`
- `CrepeTag` (`"lariv-milkdown-crepe"`): Milkdown Crepe 7.24.0 editor bundle (`lib/js/lariv-milkdown-crepe.js`) injecting `css/crepe.css`.

### Exported Go API

- `GetPlugin`, `RegisterMilkdownRoutePhaseMeta`, `RegisterMilkdownComponentPhaseMeta`, `RegisterMilkdownRoutePhase`, `RegisterMilkdownComponentPhase`
- `Tag`, `CrepeTag`
- `RegisterRoutes(app)`
- `ComponentSource(app)`, `CrepeComponentSource(app)`
- `AssetHandler()`

### Asset Pipeline (`go generate`)

[lib/generate.go](./lib/generate.go) invokes `plugins/web_components/cmd/bundle` against `web/packages.json` (Milkdown `7.24.0`, overrides for `katex` `0.19.1` and `nanoid` `6.0.2`) to produce:

- Entries: `lib/js/lariv-milkdown.js`, `lib/js/lariv-milkdown-crepe.js`, `lib/css/crepe.css`
- Copied vendor CSS: `lib/css/theme-nord.css`, `lib/css/prosemirror.css`, `lib/css/tables.css`

## Examples

Verified, runnable counterparts live in [lib/example_test.go](./lib/example_test.go).

### 1. Registering the route and both custom elements

```go
app := &core.App{}
_ = httplib.ProvideRoutesPhase{}.Begin(app)
app.SetItem(&map[string]webcomponents.Component{}, "web_components")

_ = (milkdown.RegisterMilkdownRoutePhase{}).Begin(app)
_ = (milkdown.RegisterMilkdownComponentPhase{}).Begin(app)

reg, _ := webcomponents.FromApp(app)
fmt.Println("milkdown registered:", reg[milkdown.Tag].Version != "")
fmt.Println("crepe registered:", reg[milkdown.CrepeTag].Version != "")
fmt.Println("has prosemirror css:", strings.Contains(reg[milkdown.Tag].Source, "/milkdown/css/prosemirror.css?v="))
fmt.Println("has crepe css:", strings.Contains(reg[milkdown.CrepeTag].Source, "/milkdown/css/crepe.css?v="))
```

Output:

```text
milkdown registered: true
crepe registered: true
has prosemirror css: true
has crepe css: true
```

### 2. Serving embedded CSS with cache-busting and ETag headers

```go
handler, _ := milkdown.AssetHandler()
mux := http.NewServeMux()
mux.Handle("GET /milkdown/{file...}", handler)

rec := httptest.NewRecorder()
mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/milkdown/css/theme-nord.css", nil))
fmt.Println("status:", rec.Code)
fmt.Println("content-type:", rec.Header().Get("Content-Type"))
fmt.Println("cache:", rec.Header().Get("Cache-Control"))
fmt.Println("has etag:", rec.Header().Get("ETag") != "")

stale := httptest.NewRecorder()
mux.ServeHTTP(stale, httptest.NewRequest(http.MethodGet, "/milkdown/css/theme-nord.css?v=stale", nil))
fmt.Println("stale status:", stale.Code)
```

Output:

```text
status: 200
content-type: text/css; charset=utf-8
cache: no-cache
has etag: true
stale status: 404
```

## Key Design Decisions

- **Placeholder injection for cache-busted shadow-DOM CSS**: Both JS bundles contain `"__LARIV_MILKDOWN_ASSETS__"`. `componentSource` resolves each stylesheet via `httplib.Path`, appends `?v=<sha256>`, double-JSON-encodes the payload as a JS string literal for `JSON.parse("...")`, and replaces the placeholder once. Because `webcomponents.Register` hashes the substituted source, updating any CSS asset automatically invalidates the component script URL.
- **Deterministic stylesheet ordering**: `cssOrder` enforces `prosemirror.css` -> `tables.css` -> `theme-nord.css` so theme rules override base ProseMirror and table styles inside the shadow root.
- **Route phase must precede component phase**: `ComponentSource` and `CrepeComponentSource` fail if the `lariv_milkdown.asset` route is not yet mounted on `app`, because URLs are never hardcoded outside `RegisterRoutes`.
- **Single-pass embedded index**: `loadIndex` walks only `css/` (not `js/`) once via `sync.OnceValues` and verifies all required stylesheets in `cssOrder` and `crepeCSSOrder` are present before returning.
- **ETag revalidation via `http.ServeContent`**: `AssetHandler` passes `time.Time{}` and sets `ETag: "<sha256>"`, handling `If-None-Match` (`304`), `HEAD`, and `Range` for both versioned and unversioned requests while returning `404` on mismatched `?v=`.
