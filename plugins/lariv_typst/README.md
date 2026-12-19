# `lariv.typst`

`lariv.typst` (`v0.0.1`, fingerprint `577a6b92-f242-4cc7-a70f-76b7a5a428bf`) embeds and serves the `<lariv-typst>` custom element, brotli-compressed Typst compiler/renderer WASM binaries, and 21 pinned fonts under `GET /typst/{file...}`, with optional runtime font loading from `[lariv_typst]` in `config.toml`.

## Lifecycle & Dependencies

Plugin dependencies: `lariv.web_components` (`d9e07f18-cbd7-4018-88a7-45b66b7ff49c`) and `lariv.http_server` (`13d02b15-5b90-45f4-9530-8531cd408486`).

```mermaid
flowchart LR
    subgraph Build["Build time (go generate)"]
        direction LR
        P["web/packages.json + assets.json"] --> B["web_components/cmd/bundle -brotli"]
        S["web/src/lariv-typst.js"] --> B
        B --> E["lib/js/*.js, lib/wasm/*.wasm.br, lib/fonts/*"]
    end

    subgraph Register["Register phases"]
        direction LR
        HR["http_server provide_routes"] --> RR["lariv.typst.register_route"]
        HF["http_server provide_html_frags"] --> RR
        WC["web_components provide"] --> RR
        RR --> RC["lariv.typst.register_component"]
        WC --> RC
    end

    subgraph Serve["Serve startup & runtime"]
        direction LR
        E --> RR
        RR --> R1["GET /typst/{file...}"]
        RR --> CFG["config.lariv_typst + startup hook"]
        CFG -->|"after config.toml parse"| LF["loadConfiguredFontsOnApp"]
        LF -->|"merge fonts + re-hash"| C1["web_components: lariv-typst"]
        RC --> C1
    end
```

- `lariv.typst.register_route` (`7c1a2867-3d89-4df4-ab23-b8f010e70c61`): depends on `httpserverlib.ProvideRoutesPhaseMeta`, `httpserverlib.ProvideHTMLFragsPhaseMeta`, and `webcomponentslib.ProvideWebComponentsPhaseMeta`; initializes `config.lariv_typst` if absent, mounts `GET /typst/{file...}`, and registers `loadConfiguredFontsOnApp` via `httplib.RegisterServeStartup`.
- `lariv.typst.register_component` (`00b16a80-e7f9-43bc-afac-ff242bdca67a`): depends on `RegisterTypstRoutePhaseMeta` and `webcomponentslib.ProvideWebComponentsPhaseMeta`; fills embedded WASM and font URLs into the bundle and registers `Tag` with `lariv.web_components`.

## Bus Keys

| Key path on `*core.App` | Go type | R/W | Stage / Notes |
| --- | --- | --- | --- |
| `config.lariv_typst` | `*Config` | R/W | Initialized to `&Config{}` in `RegisterTypstRoutePhase.Begin` if absent; read in `loadConfiguredFontsOnApp` |
| `lariv_typst.assets` | `*appAssets` | R/W | Per-app thread-safe clone of embedded asset index; extended with configured fonts at serve startup |
| `routes` | `*map[string]core.AppGetter[httplib.Route]` | R/W | Mounted via `httplib.Mount` under owner `"lariv_typst"`, name `"asset"` (`GET /typst/{file...}`) |
| `route_keys.lariv_typst.asset` | `string` | W | Reverse-lookup key written by `httplib.Mount` and resolved via `httplib.Path` |
| `http_server.serve_startup` | `*[]httplib.ServeStartupHook` | W | Receives `loadConfiguredFontsOnApp` in `RegisterTypstRoutePhase.Begin` |
| `web_components` | `*map[string]webcomponents.Component` | R/W | Registered in `RegisterTypstComponentPhase.Begin`; `reg[Tag]` overwritten in `loadConfiguredFontsOnApp` when extra fonts load |

## Surface Area

### HTTP Route

| Owner / Name | Method & Pattern | Handler | Caching & Encoding |
| --- | --- | --- | --- |
| `lariv_typst` / `asset` | `GET /typst/{file...}` | `AssetHandlerFor(app)` | Matching `?v=`: `public, max-age=31536000, immutable`; missing `?v=`: `no-cache`; stale `?v=`: `404`; `ETag` / `If-None-Match` (`304`), `HEAD`, and `Range` via `http.ServeContent`. `.wasm.br` assets are served under `.wasm` keys with `Content-Type: application/wasm` and `Content-Encoding: br`. |

### Embedded Assets

- Custom element: `Tag` (`"lariv-typst"`, `lib/js/lariv-typst.js`).
- WASM binaries (brotli-compressed, served without `.br` suffix):
  - `typst_ts_web_compiler_bg.wasm`
  - `typst_ts_renderer_bg.wasm`
- Fonts (21 files under `fonts/`):
  - `DejaVuSansMono` (4 TTF)
  - `LiberationSans` (4 TTF)
  - `LibertinusSerif` (6 OTF)
  - `NewCM10` (4 OTF)
  - `NewCMMath` (3 OTF)

### Configuration & Extra Font Sources

`Config` maps to `[lariv_typst]` in `config.toml`:

```toml
[lariv_typst]
fonts = [
  "/path/to/LocalFont.ttf",
  "file:///path/to/Another.otf",
  "https://example.com/CustomFont.ttf",
  "googlefontsgit://ofl/spacemono",
]
```

Supported font sources in `LoadConfiguredFonts`:

- Local filesystem paths (with or without `file://` prefix)
- `http://` and `https://` URLs (30s client timeout)
- `googlefontsgit://<license>/<fontname>` (also accepts `googlefontsgit:<license>/<fontname>`): fetches `METADATA.pb` from `https://raw.githubusercontent.com/google/fonts/master/<license>/<fontname>/METADATA.pb` and downloads referenced `.ttf`, `.otf`, `.ttc`, `.otc` files.

Each font file must be non-empty and at most 50 MiB (`50 << 20` bytes).

### Exported Go API

- `GetPlugin`, `RegisterTypstRoutePhaseMeta`, `RegisterTypstComponentPhaseMeta`, `RegisterTypstRoutePhase`, `RegisterTypstComponentPhase`
- `Tag`
- `Config`, `LoadConfiguredFonts(ctx, sources)`
- `RegisterRoutes(app)`
- `ComponentSource(app)`
- `AssetHandler()`, `AssetHandlerFor(app)`

### Asset Pipeline (`go generate`)

[lib/generate.go](./lib/generate.go) runs `plugins/web_components/cmd/bundle -brotli` against `web/packages.json` (`@myriaddreamin/typst.ts`, `typst-ts-web-compiler`, `typst-ts-renderer` `0.7.0`) and `web/assets.json` (21 SHA-256-pinned fonts), outputting `lib/js/lariv-typst.js`, `lib/wasm/*.wasm.br`, and `lib/fonts/*`.

## Examples

Verified, runnable counterparts live in [lib/example_test.go](./lib/example_test.go).

### 1. Registering the route, config slot, and component

```go
app := &core.App{}
_ = httplib.ProvideRoutesPhase{}.Begin(app)
app.SetItem(&map[string]webcomponents.Component{}, "web_components")

_ = (typst.RegisterTypstRoutePhase{}).Begin(app)
_ = (typst.RegisterTypstComponentPhase{}).Begin(app)

reg, _ := webcomponents.FromApp(app)
src := reg[typst.Tag].Source
_, hasCfg := app.GetItem[*typst.Config]("config", "lariv_typst")
fmt.Println("component registered:", reg[typst.Tag].Version != "")
fmt.Println("config slot ready:", hasCfg)
fmt.Println("has compiler wasm:", strings.Contains(src, "/typst/typst_ts_web_compiler_bg.wasm?v="))
fmt.Println("has renderer wasm:", strings.Contains(src, "/typst/typst_ts_renderer_bg.wasm?v="))
fmt.Println("has embedded font:", strings.Contains(src, "/typst/fonts/LibertinusSerif-Regular.otf?v="))
```

Output:

```text
component registered: true
config slot ready: true
has compiler wasm: true
has renderer wasm: true
has embedded font: true
```

### 2. Serving brotli-encoded WASM and embedded fonts

```go
handler, _ := typst.AssetHandler()
mux := http.NewServeMux()
mux.Handle("GET /typst/{file...}", handler)

wasmRec := httptest.NewRecorder()
mux.ServeHTTP(wasmRec, httptest.NewRequest(http.MethodGet, "/typst/typst_ts_web_compiler_bg.wasm", nil))
fmt.Println("wasm status:", wasmRec.Code)
fmt.Println("wasm type:", wasmRec.Header().Get("Content-Type"))
fmt.Println("wasm encoding:", wasmRec.Header().Get("Content-Encoding"))
fmt.Println("wasm cache:", wasmRec.Header().Get("Cache-Control"))

fontRec := httptest.NewRecorder()
mux.ServeHTTP(fontRec, httptest.NewRequest(http.MethodGet, "/typst/fonts/LibertinusSerif-Regular.otf", nil))
fmt.Println("font status:", fontRec.Code)
fmt.Println("font type:", fontRec.Header().Get("Content-Type"))
fmt.Println("font encoding:", fmt.Sprintf("%q", fontRec.Header().Get("Content-Encoding")))

stale := httptest.NewRecorder()
mux.ServeHTTP(stale, httptest.NewRequest(http.MethodGet, "/typst/typst_ts_web_compiler_bg.wasm?v=stale", nil))
fmt.Println("stale status:", stale.Code)
```

Output:

```text
wasm status: 200
wasm type: application/wasm
wasm encoding: br
wasm cache: no-cache
font status: 200
font type: font/otf
font encoding: ""
stale status: 404
```

## Key Design Decisions

- **Brotli WASM served under uncompressed route names**: `buildIndex` strips `wasm/` and the trailing `.br` so `typst_ts_web_compiler_bg.wasm.br` is indexed as `typst_ts_web_compiler_bg.wasm`, while flagging `brotli: true` so `AssetHandlerFor` always emits `Content-Encoding: br` and `Content-Type: application/wasm`.
- **Per-app asset store & late font loading**: Each `*core.App` gets a mutex-protected clone of the embedded index at `lariv_typst.assets`. Configured fonts are fetched in `http_server`'s serve-startup hook (after `config.toml` is parsed) without mutating the process-global embedded index. `loadConfiguredFontsOnApp` writes directly to `reg[Tag]` with a recomputed SHA-256 version because `webcomponents.Register` rejects duplicate tags.
- **No explicit `lariv.config` dependency**: `RegisterTypstRoutePhase.Begin` lazily writes `&Config{}` at `("config", "lariv_typst")` rather than declaring a plugin dependency on `lariv.config`.
- **Deterministic font ordering & collision handling**: `ComponentSource` sorts all `fonts/` keys before marshaling `"__LARIV_TYPST_ASSETS__"` so bundle bytes and SHA-256 versions are deterministic. Duplicate font filenames are disambiguated with an 8-hex-char SHA-256 prefix (`fonts/<hash8>-<name>`).
- **Placeholder injection & cache safety**: `ComponentSource` double-JSON-encodes the `assetRefs` payload inside `"__LARIV_TYPST_ASSETS__"` for `JSON.parse("...")`. Stale `?v=` values return `404` rather than serving mismatched WASM or font versions.
- **`LoadConfiguredFonts` returns unexported `assetIndex`**: External callers can pass configured font sources through `[lariv_typst]` in `config.toml` and `httplib.RunServeStartup`, or inspect the returned map internally within package `lib`.
