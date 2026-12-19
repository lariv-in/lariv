# `lariv.grapejs`

`lariv.grapejs` (`v0.0.1`, fingerprint `c845cd35-9e6c-4dcd-8569-1cf1f0730495`) provides the `<lariv-grapejs>` visual page builder custom element, vendored GrapesJS 0.22.6 CSS/JS assets served under `GET /grapejs/{file...}`, extensible bus registries for blocks, components, traits, and themes, and HTML publishing helpers.

## Lifecycle & Dependencies

Plugin dependencies: `lariv.web_components` (`d9e07f18-cbd7-4018-88a7-45b66b7ff49c`) and `lariv.http_server` (`13d02b15-5b90-45f4-9530-8531cd408486`).

```mermaid
flowchart LR
    subgraph Build["Build time (go generate)"]
        direction LR
        A["web/assets.json (GrapesJS 0.22.6)"] --> B["web_components/cmd/bundle"]
        S["web/src/lariv-grapejs.js"] --> B
        B --> E["lib/js/lariv-grapejs.js + lib/vendor/grapes.min.*"]
    end

    subgraph Provide["Provide phase"]
        direction LR
        PG["lariv.grapejs.provide"] --> BUS["grapejs.{blocks,components,traits,themes}"]
        EXT["Other plugins"] -.->|"RegisterBlock / RegisterComponent / RegisterTrait / RegisterTheme"| BUS
    end

    subgraph Register["Register phases"]
        direction LR
        PG --> RR["lariv.grapejs.register_route"]
        HR["http_server provide_routes"] --> RR
        HF["http_server provide_html_frags"] --> RR
        WC["web_components provide"] --> RR
        RR --> RC["lariv.grapejs.register_component"]
        PG --> RC
        WC --> RC
        E --> RR
        RR --> R1["GET /grapejs/{file...}"]
        RC --> C1["web_components: lariv-grapejs"]
    end
```

- `lariv.grapejs.provide` (`00344d41-7a52-464b-ad15-9d4f211ab5e3`): calls `SeedBus` and `SeedDefaults` (37 blocks, 42 component types, 2 custom traits, 9 themes). `End` deletes `"grapejs"` (`BusNamespace`) from `*core.App`.
- `lariv.grapejs.register_route` (`9e4f7ae3-2e4d-400e-ae7c-aa42a1de1104`): depends on `ProvideGrapeJSPhaseMeta`, `httpserverlib.ProvideRoutesPhaseMeta`, `httpserverlib.ProvideHTMLFragsPhaseMeta`, and `webcomponentslib.ProvideWebComponentsPhaseMeta`; mounts `GET /grapejs/{file...}`.
- `lariv.grapejs.register_component` (`ddf6584a-9246-4740-bdff-4570efd46887`): depends on `ProvideGrapeJSPhaseMeta`, `RegisterGrapeJSRoutePhaseMeta`, and `webcomponentslib.ProvideWebComponentsPhaseMeta`; injects cache-busted `grapes.min.css` and `grapes.min.js` URLs into the bundle and registers `Tag`.

## Bus Keys

| Key path on `*core.App` | Go type | R/W | Stage / Notes |
| --- | --- | --- | --- |
| `grapejs.blocks` | `*map[string]any` (values `Block`) | R/W | Seeded in `Provide` with 37 built-in blocks; deleted in `Provide.End` |
| `grapejs.components` | `*map[string]any` (values `Component`) | R/W | Seeded in `Provide` with 42 built-in component types; deleted in `Provide.End` |
| `grapejs.traits` | `*map[string]any` (values `Trait`) | R/W | Seeded in `Provide` with 2 custom traits; deleted in `Provide.End` |
| `grapejs.themes` | `*map[string]any` (values `Theme`) | R/W | Seeded in `Provide` with 9 themes; deleted in `Provide.End` |
| `routes` | `*map[string]core.AppGetter[httplib.Route]` | R/W | Mounted via `httplib.Mount` under owner `"lariv_grapejs"`, name `"asset"` (`GET /grapejs/{file...}`) |
| `route_keys.lariv_grapejs.asset` | `string` | W | Reverse-lookup route key written by `httplib.Mount` and resolved via `httplib.Path` |
| `web_components` | `*map[string]webcomponents.Component` | W | Populated with `"lariv-grapejs"` in `RegisterGrapeJSComponentPhase.Begin` |

## Surface Area

### HTTP Route

| Owner / Name | Method & Pattern | Handler | Caching |
| --- | --- | --- | --- |
| `lariv_grapejs` / `asset` | `GET /grapejs/{file...}` | `AssetHandler()` | Matching `?v=`: `public, max-age=31536000, immutable`; missing `?v=`: `no-cache`; stale `?v=`: `404`; `ETag` / `If-None-Match` (`304`), `HEAD`, and `Range` via `http.ServeContent` |

Serves `grapes.min.css` and `grapes.min.js` (vendored GrapesJS `0.22.6`).

### Bus Registries & Default Catalog

All built-in IDs use the `p_website.*` prefix:

- **Blocks** (37): categories `Layout`, `Basic`, `Media`, `Interactive`, `Counters`.
- **Component types** (42): includes the 37 block types plus internal/structural types (`p_website.lariv-region`, `p_website.lariv-content`, `p_website.hero-media`, `p_website.hero-inner`, `p_website.navbar-logo`).
- **Custom traits** (2): `p_website.src-url`, `p_website.nav-links`.
- **Themes** (9): `p_website.default`, `p_website.mvp`, `p_website.tacit`, `p_website.pico`, `p_website.water`, `p_website.marx`, `p_website.tailwind`, `p_website.daisyui`, `p_website.custom`.

Registry API:

- Types: `Block`, `Component`, `Trait`, `Theme`, `Entry[T]`
- Helpers: `HTMLBlock`, `SeedBus`, `SeedDefaults`
- Writers: `RegisterBlock`, `RegisterComponent`, `RegisterTrait`, `RegisterTheme`
- Sorted readers: `Blocks`, `Components`, `Traits`, `Themes`, `ThemeByID`
- JSON-ready slice encoders (`[{id, ...}]`): `BlocksJSON`, `ComponentsJSON`, `TraitsJSON`, `ThemesJSON`

### Publishing, Theme & DotLottie Helpers

- `BuildPublishedHTML(htmlBody, css)`: wraps fragments in `<!DOCTYPE html>...` or injects `<style>` into full HTML documents containing `<html`.
- `BuildPublishedHTMLWithTheme(htmlBody, css, themeID, theme)`: builds the document and calls `InjectThemeAssets`.
- `FinalizePublishedHTML(htmlBody, css, themeID, theme)`: runs `BuildPublishedHTMLWithTheme` followed by `InjectDotLottieScript`.
- `InjectThemeAssets(htmlDoc, themeID, theme)`: strips existing elements carrying `data-lariv-theme` before inserting theme `<script>`, `<link>`, `<style>` (head), and body JS.
- `InjectDotLottieScript(htmlDoc)`: injects `DotLottieCDNURL` (`@lottiefiles/dotlottie-wc@0.9.17`) marked with `DotLottieScriptAttr` (`data-lariv-dotlottie`) if `<dotlottie-wc` is present and the marker is not.
- `FixNavbarLogos(htmlDoc)`: rewrites `<img class="...gjs-navbar-logo...">` from `data-logo-src`/`data-logo-alt` (only when `data-logo-src` is non-empty) and syncs `ul.gjs-navbar-links` / `ul.gjs-navbar-mobile-links` from `data-nav-links` JSON.

### Lifecycle & Asset API

- `GetPlugin`, `ProvideGrapeJSPhaseMeta`, `RegisterGrapeJSRoutePhaseMeta`, `RegisterGrapeJSComponentPhaseMeta`, `ProvideGrapeJSPhase`, `RegisterGrapeJSRoutePhase`, `RegisterGrapeJSComponentPhase`
- `Tag` (`"lariv-grapejs"`), `RegisterRoutes(app)`, `ComponentSource(app)`, `AssetHandler()`
- `DotLottieCDNVersion`, `DotLottieCDNURL`, `DotLottieScriptAttr`

### Asset Pipeline (`go generate`)

[lib/generate.go](./lib/generate.go) runs `plugins/web_components/cmd/bundle` against `web/assets.json` (SHA-256-pinned `grapes.min.js` and `grapes.min.css` from GrapesJS `0.22.6`) and `web/src/lariv-grapejs.js` -> `lib/js/lariv-grapejs.js`.

## Examples

Verified, runnable counterparts live in [lib/example_test.go](./lib/example_test.go).

### 1. Seeding defaults and registering a custom theme

```go
app := &core.App{}
_ = (grapejs.ProvideGrapeJSPhase{}).Begin(app)

fmt.Println("blocks:", len(grapejs.Blocks(app)))
fmt.Println("components:", len(grapejs.Components(app)))
fmt.Println("traits:", len(grapejs.Traits(app)))
fmt.Println("themes:", len(grapejs.Themes(app)))

grapejs.RegisterTheme(app, "custom.brand", grapejs.Theme{
	Label: "Brand",
	CSS:   "body { color: navy; }",
})
t, ok := grapejs.ThemeByID(app, "custom.brand")
fmt.Println("custom theme:", ok, t.Label)
```

Output:

```text
blocks: 37
components: 42
traits: 2
themes: 9
custom theme: true Brand
```

### 2. Finalizing published HTML with theme and DotLottie script

```go
theme := &grapejs.Theme{
	Label: "Minimal",
	CSS:   "body { margin: 0; }",
}
body := `<section><dotlottie-wc src="/anim.lottie"></dotlottie-wc></section>`
doc := grapejs.FinalizePublishedHTML(body, "h1 { font-size: 2rem; }", "minimal", theme)

fmt.Println("has doctype:", strings.HasPrefix(doc, "<!DOCTYPE html>"))
fmt.Println("has page css:", strings.Contains(doc, "h1 { font-size: 2rem; }"))
fmt.Println("has theme attr:", strings.Contains(doc, `data-lariv-theme="minimal"`))
fmt.Println("has dotlottie script:", strings.Contains(doc, grapejs.DotLottieScriptAttr))
```

Output:

```text
has doctype: true
has page css: true
has theme attr: true
has dotlottie script: true
```

### 3. Synchronizing navbar logo and link lists from `data-*` attributes

```go
raw := `<nav data-logo-src="/static/logo.svg" data-logo-alt="Acme" data-nav-links="[{&quot;title&quot;:&quot;Home&quot;,&quot;path&quot;:&quot;/&quot;}]">` +
	`<img class="gjs-navbar-logo" src="placeholder.svg">` +
	`<ul class="gjs-navbar-links"><li>old</li></ul>` +
	`</nav>`
fixed := grapejs.FixNavbarLogos(raw)

fmt.Println("logo updated:", strings.Contains(fixed, `src="/static/logo.svg"`))
fmt.Println("alt updated:", strings.Contains(fixed, `alt="Acme"`))
fmt.Println("link synced:", strings.Contains(fixed, `<a class="nav-link" href="/">Home</a>`))
fmt.Println("old removed:", !strings.Contains(fixed, "<li>old</li>"))
```

Output:

```text
logo updated: true
alt updated: true
link synced: true
old removed: true
```

## Key Design Decisions

- **Order-preserving registration**: When `Order == 0`, `RegisterBlock`/`RegisterComponent`/`RegisterTrait`/`RegisterTheme` preserve an existing entry's `Order` on overwrite and assign `len(*coll)+1` to new entries. Readers sort deterministically by `(Order, ID)`.
- **Idempotent HTML post-processing**: `InjectThemeAssets` strips prior `data-lariv-theme` `<style>`, `<link>`, and `<script>` tags before inserting the replacement theme; `InjectDotLottieScript` skips injection if `data-lariv-dotlottie` is already present.
- **Placeholder injection for GrapesJS assets**: `ComponentSource` double-JSON-encodes `{"css": ..., "js": ...}` into `"__LARIV_GRAPEJS_ASSETS__"` so both vendored files carry `?v=<sha256>` resolved via `httplib.Path`. Stale `?v=` requests return `404`.
- **Historical `p_website.*` IDs**: Built-in blocks, components, traits, and themes keep their `p_website.*` prefixes for compatibility with persisted GrapesJS documents.
- **Navbar sync guards**: `FixNavbarLogos` leaves the logo `<img>` untouched when `data-logo-src` is empty or missing, and updates both desktop (`gjs-navbar-links`) and mobile (`gjs-navbar-mobile-links`) lists inside each `<nav>` block when `data-nav-links` is valid JSON.
- **Teardown removes `grapejs` bus namespace**: `ProvideGrapeJSPhase.End` deletes `"grapejs"` from `*core.App`, while the route and `<lariv-grapejs>` web component remain registered.
