# `lariv.pwa`

`lariv.pwa` (`v0.0.1`, fingerprint `50de425a-e9c2-4b19-8a8e-11c61474bf38`) provides W3C web app manifests, multi-scope `[pwa]` / `[[pwa.apps]]` configuration, composable ES-module service workers (`/serviceworker.js` + `/sw/*.js`), offline fallbacks, favicons, Android Digital Asset Links (`/.well-known/assetlinks.json`), static PWA asset serving, Apple iOS standalone `<head>` tags, and the `<lariv-pwa-install>` topbar install button.

## Lifecycle & Dependencies

```mermaid
flowchart TD
    HT["lariv.html_template"]
    CFG["lariv.config<br/>(provide_config)"]
    HS["lariv.http_server<br/>(provide_routes, provide_html_frags)"]
    WC["lariv.web_components<br/>(provide_web_components, register_routes)"]

    P["Provide: lariv.pwa.provide<br/>(SeedExtensions + lariv-pwa-install)"]
    R["Register: lariv.pwa.register<br/>(Install)"]

    P --> R
    CFG --> R
    HS --> R
    WC --> R
    HT -.->|"plugin dep"| R

    R --> I1["Seed config.pwa + pwa.config_holder"]
    I1 --> I2["Register default /sw/pwa.js (Order 0)"]
    I2 --> I3["Mount 8 GET routes"]
    I3 --> I4["Register head node (10) & topbar button (50)"]
    I4 --> I5["Publish pwa.services.*"]
```

- **Plugin dependencies**: `lariv.html_template` (`69594f49-91ea-45f2-8a28-a11051d81810`), `lariv.config` (`8f8349e5-1d0e-4265-86b9-1ae4db49919d`), `lariv.http_server` (`13d02b15-5b90-45f4-9530-8531cd408486`), `lariv.web_components` (`d9e07f18-cbd7-4018-88a7-45b66b7ff49c`).
- **Phase dependencies** (`lariv.pwa.register`): `ProvidePwaPhaseMeta`, `configlib.ProvideConfigPhaseMeta`, `httpserverlib.ProvideRoutesPhaseMeta`, `httpserverlib.ProvideHTMLFragsPhaseMeta`, `webcomponentslib.ProvideWebComponentsPhaseMeta`, and `webcomponentslib.RegisterWebComponentsRoutePhaseMeta`.
- **Provide phase note**: `ProvidePwaPhase.Begin` calls `RegisterComponents(app)` (writing to `web_components`), though `GetPlugin().Provide` declares no `Dependencies` on `webcomponentslib.ProvideWebComponentsPhaseMeta`.

## Bus Keys

| Bus Key | Go Type | Stage | Purpose |
| --- | --- | --- | --- |
| `config.pwa` | `*PwaConfigSet` | Register (seed if absent) / Run (read) | `[pwa]` and `[[pwa.apps]]` configuration populated by `lariv.config` |
| `pwa.sw_modules` | `*map[string]any` | Provide (seed) / End (delete) | `ServiceWorkerModule` entries served at `/sw/*.js` (seeded with `/sw/pwa.js`, `Order: 0`) |
| `pwa.offline_views` | `*map[string]any` | Provide (seed) / End (delete) | Custom `http.Handler` or `func(http.ResponseWriter, *http.Request)` entries keyed by `offlineViewName` |
| `pwa.config_holder` | `*configHolder` | Register (write) | Lazily sanitizes `config.pwa` once on first access via `sync.Once` |
| `pwa.services.manifest_path` | `func(string) string` | Register (write) | Resolves manifest href for a request path |
| `pwa.services.favicon_path` | `func(string) string` | Register (write) | Resolves favicon href for a request path (`""` if `faviconPath` is empty) |
| `pwa.services.apple_head` | `func(string) string` | Register (write) | Renders Apple iOS `<head>` tags for a request path |
| `pwa.services.pwa_head` | `func(string) string` | Register (write) | Renders combined favicon, manifest, and Apple `<head>` tags |
| `pwa.services.document_title` | `func(string) string` | Register (write) | Returns `PWA_APP_NAME` for the matching scope |
| `pwa.services.sw_scope` | `func(string) string` | Register (write) | Returns SW registration scope (`""` when no extra apps are configured) |
| `pwa.services.register_sw` | `func(path, source string, order int) error` | Register (write) | Registers an extra `/sw/*.js` module |
| `web_components["lariv-pwa-install"]` | `webcomponents.Component` | Provide (write) | Embedded install button custom element (`lib/js/lariv-pwa-install.js`) |
| `head_nodes["pwa.head"]` | `webcomponents.HeadNode` | Register (write) | Full-page `<head>` contributor (`Order: 10`, fragment `lariv.pwa.head`) |
| `topbar_buttons["pwa.install"]` | `webcomponents.TopbarButton` | Register (write) | Hidden install button (`Order: 50`, fragment `lariv.pwa.install_button`) |
| `html_frags` | `*map[string]httplib.HTMLFrag` | Register (write) / Request (read) | Registers `lariv.pwa.head` and `lariv.pwa.install_button`; fallback lookup for `offlineViewName` |
| `routes` | `*map[string]core.AppGetter[httplib.Route]` | Register (write) | Mounts the 8 `GET` routes below |

## Surface Area

### HTTP Routes (owner: `"pwa"`)

| Route Name | Method & Path | Behavior |
| --- | --- | --- |
| `manifest` | `GET /app.webmanifest` | `application/manifest+json; charset=utf-8` for `?scope=` (or root); includes `related_applications` (`webapp`, plus `play` when `PWA_APP_PACKAGE_NAME` is set) |
| `favicon` | `GET /favicon.ico` | Serves `faviconPath` for `?scope=` with extension-based `Content-Type`, or 404 |
| `service_worker` | `GET /serviceworker.js` | ES module importing all registered `/sw/*.js` modules sorted by `(Order, Path)` |
| `sw_module` | `GET /sw/{path...}` | Serves registered JS source for `/sw/<path>` (404 if unregistered) |
| `offline` | `GET /offline` | Resolves `offlineViewName` in `pwa.offline_views`, then `html_frags` (404 if named and missing); renders `fragments.DefaultOffline()` when empty |
| `asset_links` | `GET /.well-known/assetlinks.json` | Digital Asset Links array for every app with both `PWA_APP_PACKAGE_NAME` and `PWA_APP_SHA256_CERT_FINGERPRINTS` |
| `static_root` | `GET /static/pwa` | Serves `staticDir` for `?scope=` without directory listings |
| `static_files` | `GET /static/pwa/{path...}` | Serves files under `staticDir` for `?scope=` without directory listings (allows `index.html`) |

### HTML Fragments, Chrome & Web Component

- `lariv.pwa.head` — viewport (`viewport-fit=cover`), favicon/manifest/Apple tags, and idempotent inline ES-module SW registration + `beforeinstallprompt`/`appinstalled` boot script (propagates `templ.GetNonce(ctx)` when set).
- `lariv.pwa.install_button` — `<lariv-pwa-install hidden></lariv-pwa-install>`.
- `plugins/pwa/lib/fragments`: generated templ components `InstallButton` and `DefaultOffline`.
- Web component: `lariv-pwa-install` (embedded from `lib/js/lariv-pwa-install.js`), imports `./lariv-icon.js`.
- Default SW module: `/sw/pwa.js` (embedded from `lib/js/default_sw.js`).

### Exported Go API (`plugins/pwa/lib`)

- **Lifecycle**: `GetPlugin`, `ProvidePwaPhaseMeta`, `RegisterPhaseMeta`, `ProvidePwaPhase`, `RegisterPhase`, `Install`, `SeedExtensions`, `RegisterComponents`.
- **Config & scoping**: `DefaultImagePurpose` (`"any"`), `NormalizeScope`, `ScopeMatches`, `PwaIconConfig`, `PwaAppleIconConfig`, `PwaSplashScreenConfig`, `PwaShortcutConfig`, `PwaScreenshotConfig`, `PwaConfig`, `PwaConfigSet`.
- **URL & HTML helpers**: `ManifestHref`, `FaviconHref`, `OfflineHrefForSWScope`, `RewriteStaticSrc`, `ResolveSWScope`, `AppleHead`, `PWAHeadHTML`.
- **Service workers**: `ServiceWorkerModule`, `IsModulePath`, `RegisterServiceWorker`, `RegisteredServiceWorkers`, `EntryScript`, `LookupServiceWorker`.

## Examples

Focused snippets below have verified, runnable counterparts in [lib/example_test.go](./lib/example_test.go).

### 1. Sanitizing and resolving multi-scope configs

```go
set := pwalib.PwaConfigSet{
	PwaConfig: pwalib.PwaConfig{
		AppName:  "Lariv",
		AppScope: "/",
		AppIcons: []pwalib.PwaIconConfig{{Src: "/static/pwa/icon.png", Sizes: "192x192"}},
	},
	Apps: []pwalib.PwaConfig{
		{AppName: "Kiosk", AppScope: "/kiosk/", StaticDir: "./kiosk"},
		{AppName: "Duplicate Kiosk", AppScope: "/kiosk"},
		{AppName: "Orders", AppScope: "/kiosk/orders/"},
	},
}.Sanitize()

cfg := set.Resolve("/kiosk/orders/42")
kiosk := set.Resolve("/kiosk/home")
fmt.Println("extra apps:", len(set.Apps))
fmt.Println("orders app:", cfg.AppName, "sw scope:", pwalib.ResolveSWScope(set, "/kiosk/orders/42"))
fmt.Println("kiosk icon:", pwalib.RewriteStaticSrc(nil, "/static/pwa/icon.png", kiosk))
fmt.Println("root icon purpose:", set.AppIcons[0].Purpose)
```

Output:

```text
extra apps: 2
orders app: Orders sw scope: /kiosk/orders/
kiosk icon: /static/pwa/icon.png?scope=/kiosk
root icon purpose: any
```

### 2. Composing service worker modules

```go
app := &core.App{}
_ = pwalib.RegisterServiceWorker(app, pwalib.ServiceWorkerModule{
	Path:   "/sw/z.js",
	Source: "console.log('z');",
	Order:  10,
})
_ = pwalib.RegisterServiceWorker(app, pwalib.ServiceWorkerModule{
	Path:   "/sw/a.js",
	Source: "console.log('a');",
	Order:  10,
})
_ = pwalib.RegisterServiceWorker(app, pwalib.ServiceWorkerModule{
	Path:   "/sw/core.js",
	Source: "console.log('core');",
	Order:  0,
})
_ = pwalib.RegisterServiceWorker(app, pwalib.ServiceWorkerModule{
	Path:   "/sw/core.js",
	Source: "console.log('ignored duplicate');",
	Order:  99,
})

fmt.Print(pwalib.EntryScript(app))
```

Output:

```text
import "/sw/core.js";
import "/sw/a.js";
import "/sw/z.js";
```

### 3. Rendering Apple iOS `<head>` tags

```go
tags := pwalib.AppleHead(pwalib.PwaConfig{
	AppName:      "Lariv Portal",
	AppShortName: "Lariv",
	AppIcons:     []pwalib.PwaIconConfig{{Src: "/static/pwa/icon-192.png", Sizes: "192x192"}},
})
fmt.Println(tags)
```

Output:

```text
<meta name="mobile-web-app-capable" content="yes"><meta name="apple-mobile-web-app-capable" content="yes"><meta name="apple-mobile-web-app-status-bar-style" content="default"><meta name="apple-mobile-web-app-title" content="Lariv"><link rel="apple-touch-icon" href="/static/pwa/icon-192.png" sizes="192x192">
```

## Key Design Decisions

- **Longest-prefix multi-scope resolution**: `PwaConfigSet.Sanitize` deduplicates `[[pwa.apps]]` scopes (first wins) and defaults empty icon/screenshot `Purpose` to `"any"`. `Resolve` picks the longest boundary-matched scope (`ScopeMatches` ensures `/kiosk` does not match `/kioskette`).
- **Lazy config sanitization**: `Install` stores a `*configHolder` backed by `sync.Once` so `config.pwa` is sanitized on first request after `lariv.config` finishes decoding `config.toml`.
- **Trailing slash on non-root SW scopes**: `ResolveSWScope` returns `""` when no extra apps are configured, `"/"` for root, and `scope + "/"` for nested apps so the service worker does not claim sibling paths.
- **Relocation-aware service workers**: `EntryScript` derives any prefix before `/sw/` from the `pwa.sw_module` route template, and `LookupServiceWorker` rewrites `const OFFLINE_BASE = "/offline";` inside `/sw/pwa.js` when the `offline` route is relocated via `RelocateOwner`.
- **Selective default SW caching**: `default_sw.js` pre-caches the scoped `/offline` URL, calls `skipWaiting()` and `clients.claim()`, serves same-origin `GET /web-components/*` cache-first **only when `?v=` is present**, and falls back to the cached offline URL on failed `navigate` requests.
- **Duplicate SW registrations keep first**: `RegisterServiceWorker` validates paths (`IsModulePath` requires `/sw/*.js`, rejecting `..`, `?`, and `#`) and ignores duplicates so install order wins.
- **Executable-relative `staticDir` & no directory listings**: `resolveStaticDir` resolves relative `StaticDir` paths against `os.Executable()`'s directory, not the process CWD. `noDirListingFS` returns `os.ErrNotExist` for directories lacking `index.html`.
- **Strict named `offlineViewName` lookup**: When `OfflineViewName` is configured, `offlineHandler` checks `pwa.offline_views` then `html_frags` and returns 404 if absent; `fragments.DefaultOffline()` is only served when `OfflineViewName` is empty.
- **Extra manifest JSON fields**: `manifestDocument` includes `icons_apple`, `splash_screen`, and `status_bar_color` alongside standard W3C fields.
- **No Go-level `Provide` dependency on `web_components`**: `ProvidePwaPhase.Begin` calls `RegisterComponents`, so the host must run `webcomponentslib.ProvideWebComponentsPhaseMeta` before `lariv.pwa.provide`.
