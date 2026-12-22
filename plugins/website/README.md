# `lariv.website`

`lariv.website` (`v0.0.1`, fingerprint `e4cf284a-e717-4ae0-8f84-6eff367b317d`) maps database-backed public URL routes (`website.db_routes`) to filesystem HTML/template VNodes with an in-memory `RouteCache` (exact, `ltree`, and wildcard matching plus reverse VNode invalidation), custom `html/template` helpers and Markdown rendering, GrapesJS visual page builder integration, singleton custom theme preferences, typed bus services, an embedded web component, HTML fragments, and dashboard administration routes.

## Lifecycle & Dependencies

```mermaid
flowchart TD
    subgraph External["External Plugin Phases"]
        CFG["lariv.config<br/>(provide_config)"]
        PG["lariv.pgdb<br/>(provide_pgdb, register_config)"]
        MG["lariv.migration<br/>(provide_migrations)"]
        HS["lariv.http_server<br/>(provide_routes, provide_html_frags)"]
        WC["lariv.web_components<br/>(provide, register_route)"]
        US["lariv.users<br/>(register)"]
        DB["lariv.dashboard<br/>(provide_apps, register)"]
        FS["lariv.filesystem<br/>(provide, register)"]
        CM["lariv.codemirror<br/>(provide, register)"]
        GJ["lariv.grapejs<br/>(provide, register_route, register_component)"]
    end

    subgraph P["Provide"]
        WP["lariv.website.provide<br/>(SeedExtensions, RegisterComponents)"]
    end

    subgraph R["Register"]
        WR["lariv.website.register<br/>(Install)"]
        WCF["seed config.website, allowed_roles,<br/>website.route_cache"]
        WM["installModel (2 pgdb.Models)"]
        WS["installServices (5 bus funcs)"]
        WFSH["installFSChangeHook (filesystem.on_change)"]
        WMI["installMigration (website v1)"]
        WRO["installRoutes (1 replaced + 18 mounted;<br/>40 handlers total)"]
        WT["installTile (dashboard.apps)"]
        WF["installFragments (4 html_frags)"]
    end

    WP --> WR
    CFG --> WR
    PG --> WR
    MG --> WR
    HS --> WR
    WC --> WR
    US --> WR
    DB --> WR
    FS --> WR
    CM --> WR
    GJ --> WR
    WR --> WCF --> WM --> WS --> WFSH --> WMI --> WRO --> WT --> WF
```

Phase metadata exported from `plugins/website/lib`:

| Phase Meta | Phase Name | Stage | Fingerprint |
| --- | --- | --- | --- |
| `ProvideWebsitePhaseMeta` | `lariv.website.provide` | Provide | `36e3fe2e-fed2-433d-89b3-5ee19fe3cdcb` |
| `RegisterPhaseMeta` | `lariv.website.register` | Register | `5490a500-b16d-4f05-baf6-17f0aff5725b` |

During shutdown, `ProvideWebsitePhase.End` executes `delete(*app, "website")`; `RegisterPhase.End` is a no-op.

Plugin dependencies (`GetPlugin().Dependencies`):

| Plugin Name | Version | Fingerprint |
| --- | --- | --- |
| `lariv.html_template` | `v0.0.1` | `69594f49-91ea-45f2-8a28-a11051d81810` |
| `lariv.config` | `v0.0.1` | `8f8349e5-1d0e-4265-86b9-1ae4db49919d` |
| `lariv.pgdb` | `v0.0.1` | `cd31135f-df64-4153-bdba-e6b7046de967` |
| `lariv.migration` | `v0.0.1` | `4cbeb23e-f98f-4e8c-9452-d5fdb8062881` |
| `lariv.http_server` | `v0.0.1` | `13d02b15-5b90-45f4-9530-8531cd408486` |
| `lariv.web_components` | `v0.0.1` | `d9e07f18-cbd7-4018-88a7-45b66b7ff49c` |
| `lariv.users` | `v0.0.1` | `7edd2810-b778-4441-84b1-d25c3b25ea47` |
| `lariv.dashboard` | `v0.0.1` | `cd33d91e-9170-4796-9cd0-7f71a9b6dd3e` |
| `lariv.filesystem` | `v0.0.1` | `9d9d86f2-a618-42a3-a86a-f21c0d409fcb` |
| `lariv.codemirror` | `v0.0.1` | `d6047760-0819-4294-b095-78bca2edfd61` |
| `lariv.grapejs` | `v0.0.1` | `c845cd35-9e6c-4dcd-8569-1cf1f0730495` |
| `lariv.markdown` | `v0.0.1` | `478366aa-2a57-4073-9c73-2251e6ed8be9` |

`RegisterPhaseMeta` declares 19 phase dependencies: `ProvideWebsitePhaseMeta`, `configlib.ProvideConfigPhaseMeta`, `pgdblib.ProvidePgDBPhaseMeta`, `pgdblib.RegisterPgDBConfigPhaseMeta`, `migrationlib.ProvideMigrationPhaseMeta`, `httpserverlib.ProvideRoutesPhaseMeta`, `httpserverlib.ProvideHTMLFragsPhaseMeta`, `webcomponentslib.ProvideWebComponentsPhaseMeta`, `webcomponentslib.RegisterWebComponentsRoutePhaseMeta`, `userslib.RegisterPhaseMeta`, `dashboardlib.ProvideAppsPhaseMeta`, `dashboardlib.RegisterPhaseMeta`, `filesystemlib.ProvideFilesystemPhaseMeta`, `filesystemlib.RegisterPhaseMeta`, `larivcodemirrorlib.ProvideCodemirrorPhaseMeta`, `larivcodemirrorlib.RegisterCodemirrorPhaseMeta`, `larivgrapejslib.ProvideGrapeJSPhaseMeta`, `larivgrapejslib.RegisterGrapeJSRoutePhaseMeta`, and `larivgrapejslib.RegisterGrapeJSComponentPhaseMeta`. (`lariv.html_template` and `lariv.markdown` are plugin-level dependencies without phase edges.)

## Bus Keys

| Key Path | Go Type | Access | Stage / Purpose |
| --- | --- | --- | --- |
| `db.pg` | `*pgxpool.Pool` | Read | Runtime queries, migrations, and template SQL helpers (`lariv.pgdb`) |
| `config.website` | `*WebsiteConfig` | Read / Write | `[website]` config defaults seeded in `Install`; read via `Config(app)` |
| `migrations` | `*migration.Registry` | Write | Registers migration `"website"` v1 (`create_website`) |
| `routes` | `*map[string]core.AppGetter[http_server.Route]` | Read / Write | Captures prior `GET /{$}` fallback; replaces `/` and mounts 18 route specs |
| `route_keys.dashboard.launchpad` | `string` | Read | Fallback redirect on `/` for signed-in users (`httplib.Path`) |
| `route_keys.users.login` | `string` | Read | Fallback redirect on `/` for anonymous users (`httplib.Path`) |
| `route_keys.filesystem.{node,file_select,file_selected,upload}` | `string` | Read | File picker, preview links, and uploads in admin forms (`httplib.Path`) |
| `html_frags` | `*map[string]http_server.HTMLFrag` | Write | Registers `lariv.website.{document,nav,body,builder_document}` |
| `web_components` | web component registry | Write | Registers `lariv-website-page-source` during `Provide` |
| `dashboard.apps.lariv.website` | `dashboard.AppTile` | Write | Launchpad tile (`RoleAdmin`, icon `world`, `PluginTypeApp`) |
| `models.filesystem.node` | `*pgdb.Model` | Read | Optional `ManyToOne` constraints for `page_id` and custom theme CSS/JS VNodes |
| `models.website.db_route` | `*pgdb.Model` | Write / Read | `website.db_routes` (default search: `path`; `LuceneExclude: ["grapes_project"]`) |
| `models.website.website_preferences` | `*pgdb.Model` | Write / Read | `website.website_preferences` (singleton `id = 1`) |
| `filesystem.services.{get_node,get_by_path,open_node,replace_content,create_file_at,list_descendants}` | `filesystem` service funcs | Read | VNode lookups, directory scanning, template reads, media streaming, builder saves, and uploads |
| `filesystem.on_change.lariv.website` | `filesystem.OnNodeChangeFunc` | Write | Triggers `RouteCache.HandleNodeChange` on VNode mutations |
| `users.guards.auth` | `func(*core.App, http.Handler) http.Handler` | Read | Base auth middleware wrapped by `requireAdmin` |
| `users.guards.optional_auth` | `func(*core.App, http.Handler) http.Handler` | Read | Wraps `GET /{$}` so fallback redirect distinguishes signed-in vs anonymous |
| `users.current_user` | `func(context.Context) (int64, string, bool, bool)` | Read | Resolves `users.Actor` for admin role checks and home redirect |
| `grapejs.{blocks,components,traits,themes}` | GrapesJS registries | Read | Serialized into builder config JSON; resolves themes for rendering |
| `pwa.services.{document_title,manifest_path,favicon_path,apple_head,pwa_head}` | `func(string) string` | Read (optional) | Document chrome metadata for template functions and root context |
| `app.{document_title,manifest_path,favicon_path}` | `string` | Read (optional) | Fallback chrome metadata when `pwa.services.*` is absent |
| `website.allowed_roles` | `[]string` | Write / Read | Seeded to `[RoleAdmin]` in `Install`; superusers always pass `requireAdmin` |
| `website.route_cache` | `*RouteCache` | Write / Read | Active route index, pre-parsed `html/template` trees, reverse VNode map, and Custom theme cache |
| `website.template_funcs` | `*map[string]any` | Write / Read | Seeded in `Provide`; extended via `RegisterTemplateFunc` |
| `website.services.{create_route,update_route,get_route,search_routes,delete_route}` | 5 typed func types | Write | See [Services](#services-websiteservices) below |

## Surface Area

### Configuration (`[website]`)

| Field | TOML / JSON Key | Default | Notes |
| --- | --- | --- | --- |
| `WebsiteConfig.NewPageRootDir` | `newPageRootDir` | `""` | Filesystem VNode path where "Create new HTML file" creates starter pages (`NewPageRootSegments`). |
| `WebsiteConfig.AssetsDir` | `assetsDir` | `""` | Filesystem VNode path for GrapesJS AssetManager uploads. When blank, `ResolvedAssetsDir` falls back to `"{NewPageRootDir}/assets"` or `"assets"`. |

### HTTP Routes (`routeOwner = "website"`)

`installRoutes` replaces `GET /{$}` (without `_partial`/`_nav` variants) and mounts **18** additional route specs: all `GET` mounts (10) also register `<name>_partial` and `<name>_nav`, and the `QUERY` mount (1) also registers `<name>_partial`, for **40 mounted handlers** total.

| Method | Path | Name | Guard | Partial / Nav |
| --- | --- | --- | --- | --- |
| `GET` | `/{$}` | `home` (`httplib.Replace`) | `optionalAuthGuard` | No |
| `GET` | `/{path...}` | `catch_all` | Public | Yes (`_partial`, `_nav`) |
| `GET` | `/media/{id}` | `media` | Public | Yes (`_partial`, `_nav`) |
| `GET` / `QUERY` | `/dashboard/website` | `routes_list` / `routes_list_query` | `requireAdmin` | Yes (`GET`: both; `QUERY`: `_partial`) |
| `GET` / `POST` | `/dashboard/website/preferences` | `preferences` / `preferences_post` | `requireAdmin` | `GET`: Yes |
| `GET` / `POST` | `/dashboard/website/create` | `routes_create` / `routes_create_post` | `requireAdmin` | `GET`: Yes |
| `GET` | `/dashboard/website/{id}` | `routes_detail` | `requireAdmin` | Yes |
| `GET` / `POST` | `/dashboard/website/{id}/edit` | `routes_edit` / `routes_edit_post` | `requireAdmin` | `GET`: Yes |
| `GET` / `POST` | `/dashboard/website/{id}/delete` | `routes_delete` / `routes_delete_post` | `requireAdmin` | `GET`: Yes |
| `GET` | `/dashboard/website/{id}/builder` | `builder` | `requireAdmin` | Yes |
| `GET` | `/dashboard/website/{id}/builder/project` | `builder_project_load` | `requireAdmin` | Yes |
| `POST` | `/dashboard/website/{id}/builder/project` | `builder_project_store` | `requireAdmin` | No |
| `POST` | `/dashboard/website/{id}/builder/theme` | `builder_theme_store` | `requireAdmin` | No |
| `POST` | `/dashboard/website/builder/assets` | `builder_assets_upload` | `requireAdmin` | No |

### Models & Migrations

Schema migration registered under `"website"`:

| Version | Name | Summary |
| --- | --- | --- |
| 1 | `create_website` | Enables `public.ltree` and `public.pg_trgm`; creates immutable `website.path_to_ltree(text)` (`SET search_path = public`, returns `'root'` on empty/error); creates `db_routes` (with stored generated `ltree_path`, B-tree and GiST indexes on `ltree_path`, GIN trigram index on `path`, B-tree on `page_id`, FK to `filesystem.filesystem_nodes(id) ON DELETE RESTRICT`), `route_references` (composite PK `(db_route_id, v_node_id)`, `ON DELETE CASCADE` on both FKs, index on `v_node_id`), and `website_preferences` (seeds singleton row `id = 1`, `ON DELETE SET NULL` FKs for custom theme CSS/JS). |
| 2 | `add_directory_routes` | Adds `route_type` (`'page'`/`'directory'`, default `'page'`), nullable `index_vnode_id` FK (`ON DELETE SET NULL`, partial index), `spa_mode` (default `false`), and `pretty_urls` (default `true`) to `db_routes`. |

Go structs: `DBRoute`, `RouteReference`, `WebsitePreferences`.

`pgdb` models:
- `models.website.db_route` (`Model(app)`): `website.db_routes`, default search field `path`, `ltree_path` expression `ltree_path::text`, `LuceneExclude: ["grapes_project"]`, optional `ManyToOne` constraint `"page"` on `page_id`.
- `models.website.website_preferences` (`PreferencesModel(app)`): `website.website_preferences`, optional `ManyToOne` constraints `"custom_theme_css"` and `"custom_theme_js"`.

### Services (`website.services.*`)

Typed input/output structs: `RouteInfo`, `CreateRouteInput`, `UpdateRouteInput`.

| Bus Key | Type | Notes |
| --- | --- | --- |
| `create_route` | `CreateRouteFunc` | Validates non-empty `Path`, positive `PageID` (file for `'page'`, directory for `'directory'`), optional file `IndexVNodeID`, and positive `ReferenceIDs`; `IsActive` and `PrettyURLs` default to `true`; `RouteType` defaults to `'page'`; updates `RouteCache`. |
| `update_route` | `UpdateRouteFunc` | Partial update (nil pointers preserve existing values); replaces all references when `ReferenceIDs != nil`; updates `RouteCache`. |
| `get_route` | `GetRouteFunc` | Loads `RouteInfo` including sorted `ReferenceIDs`. |
| `search_routes` | `SearchRoutesFunc` | Lucene search sorted by `Path ASC`; `limit <= 0` defaults to `20`, capped at `100`. Omits `ReferenceIDs`. |
| `delete_route` | `DeleteRouteFunc` | Deletes route (cascading references) and evicts it from `RouteCache`. |

### GrapesJS Visual Builder, Themes & Markdown Integration

- **Theme keys**: `""` (None), `RawFileTheme` (`"raw"` — bypasses `html/template` and streams VNode bytes), `CustomThemeID` (`"p_website.custom"` — resolved from `website_preferences` CSS/JS VNodes and cached in `RouteCache`), or any theme ID registered on `lariv.grapejs`.
- **Template extensions treated as renderable**: `.html`, `.tmpl`, `.htm`, `.js`, `.css`, `.txt`, `.md`, `.json`, `.yaml`, `.yml`. Other extensions set `CachedRoute.RawFile = true`.
- **Directory routes** (`directory_route.go`): When `RouteType == "directory"`, `PageID` points to a directory VNode and descendants are indexed via `filesystem.services.list_descendants`. Matching resolves exact files (skipping literal `$param` files), base-path index (`index_vnode_id` or `index.html`) and subdirectory `index.html`, pretty URLs (`<path>.html` and `<path>/index.html`, enabled by default), dynamic `$<param>.html` (and `$<param>` directory segments) with extracted values passed under `path_params` in the template context, and optional SPA fallback (`spa_mode`). Non-HTML assets always stream raw with inferred `Content-Type` (`.mjs`, `.wasm`, `.webp`, `.avif`, `.ico`, `.ttf`, `.otf`, `.woff`, `.woff2`, `.svg`, `.lottie`, `.map`, `.webmanifest`, plus `mime.TypeByExtension`). `RouteCache.MatchRequest` prioritizes exact page routes → `ltree` page routes → directory routes (longest prefix, segment boundary) → wildcard page routes.
- **Visual builder editability**: `IsEditableHTMLName` permits `.html`, `.htm`, and `.tmpl`. Creating a route with `page_source=create_new` writes `BlankPageStarterHTML` under `Config(app).NewPageRootSegments()` (appending `.html` when no extension is given).
- **Header/footer partial workflow** (`builder_refs.go`):
  - `loadRouteRefParts` classifies linked reference files whose lowercase name contains `"header"` or `"footer"`.
  - `handleBuilderProjectLoad` splits out leading/trailing `{{ template "..." . }}` or `{% include "..." %}` directives (`ExtractPageContent`), extracts `<head>`/`<body>` from the header (`BuilderHeaderFragment`), trims trailing `</body>`/`</html>` from the footer (`BuilderFooterFragment`), and separates author `<style>` blocks while stripping `data-lariv-theme` style tags (`SplitContentStyles`).
  - `handleBuilderProjectStore` applies `grapejs.FixNavbarLogos`. Routes with header/footer refs re-wrap content with `MergeContentCSS` and `ComposePageTemplate`; standalone routes call `grapejs.FinalizePublishedHTML`. Both persist the VNode file and update `grapes_project`.
  - `handleBuilderThemeStore` updates `db_routes.theme` and, for standalone editable HTML pages, re-injects theme assets into the stored VNode file.
- **Builder asset uploads**: `POST /dashboard/website/builder/assets` parses up to `32 MiB` multipart uploads, stores files under `Config(app).AssetsDirSegments()`, and returns `{"data": [{"src": "/media/<id>", "name": "..."}]}`.
- **Media streaming**: `GET /media/{id}` serves VNode bytes with `Cache-Control: public, max-age=3600` and uses `http.ServeContent` when the reader implements `io.ReadSeeker` (enabling range requests).
- **Built-in template functions** (`template_funcs.go`, extensible via `RegisterTemplateFunc`):
  - Chrome & request: `csrf_token` (currently returns `""`), `title`, `app_manifest_path`, `favicon_path`, `apple_pwa_head`, `pwa_head`, `path`, `slug`, `param`, `first`, `media_url`.
  - Time formatting: `format_datetime`, `format_date` (formatted in `usersLib.Location(app, ctx)`; UTC in pre-compile stubs; trailing format args ignored).
  - Markdown: `markdown` (sanitized via `larivmarkdown.RenderSafe`), `markdown_unsafe` (unsanitized HTML via `gomarkdown`).
  - Database queries (read via `db.pg`): `query`, `query_where` (replaces `?` with `$1..$N`, skipping `nil` args), `m2m_list`, `m2o` (falls back to `created_by_id`), `get`. Table and FK identifiers are validated with regexes before quoting.

### Web Components & HTML Fragments

Embedded custom element registered during `Provide` via `lariv.web_components`:

- `lariv-website-page-source` (`lib/js/lariv-website-page-source.js`) — form-associated mode switcher toggling between `"existing"` (`slot="existing"`), `"create_new"` (`slot="create"`), and `"directory"` (`slot="directory"`), disabling controls in inactive slots so only the active input submits.

HTML fragments registered in `lariv.http_server` (from package `plugins/website/lib/fragments`):

- `FragDocument` (`"lariv.website.document"`) — `Shell`
- `FragNav` (`"lariv.website.nav"`) — `Nav`
- `FragBody` (`"lariv.website.body"`) — `Body`
- `FragBuilderDocument` (`"lariv.website.builder_document"`) — `BuilderDocument` (escapes `</` as `<\/` in the inline `data-grapejs-config` JSON script)

## Examples

All snippets below have verified, runnable counterparts in [lib/example_test.go](./lib/example_test.go) (no Postgres required).

### 1. Normalizing paths, converting to `ltree`, and matching wildcards

```go
fmt.Println("root:", websitelib.NormalizeRoutePath("///"))
fmt.Println("about:", websitelib.NormalizeRoutePath("docs/getting-started/"))
fmt.Println("ltree:", websitelib.PathToLtree("/docs/getting-started"))
fmt.Println("valid static:", websitelib.ValidLtreePath("/docs/getting-started"))
fmt.Println("valid wildcard:", websitelib.ValidLtreePath("/blog/*"))
fmt.Println("match wildcard:", websitelib.MatchWildcard("/blog/*{slug}", "/blog/2026/launch"))
```

Output:

```text
root: /
about: /docs/getting-started
ltree: docs.getting_started
valid static: true
valid wildcard: false
match wildcard: true
```

### 2. Resolving configured asset and page directories

```go
cfg := websitelib.WebsiteConfig{NewPageRootDir: "/site/pages/"}
fmt.Println("default assets:", cfg.ResolvedAssetsDir())
fmt.Println("page segs:", cfg.NewPageRootSegments())
fmt.Println("asset segs:", cfg.AssetsDirSegments())

cfg.AssetsDir = "public/uploads"
fmt.Println("explicit assets:", cfg.ResolvedAssetsDir())
```

Output:

```text
default assets: site/pages/assets
page segs: [site pages]
asset segs: [site pages assets]
explicit assets: public/uploads
```

### 3. Seeding and matching `RouteCache`

```go
cache := websitelib.NewRouteCache(&core.App{})
cache.SeedTestRoutes(
	&websitelib.CachedRoute{Route: websitelib.DBRoute{ID: 1, Path: "/", IsActive: true}},
	&websitelib.CachedRoute{Route: websitelib.DBRoute{ID: 2, Path: "/blog/hello-world", IsActive: true}},
	&websitelib.CachedRoute{Route: websitelib.DBRoute{ID: 3, Path: "/blog/*", IsActive: true}},
)

ctx := context.Background()
exact, ok1 := cache.Match(ctx, "/blog/hello-world/")
wild, ok2 := cache.Match(ctx, "/blog/other-post")
_, ok3 := cache.Match(ctx, "/contact")

fmt.Println("exact:", ok1, exact.Route.ID, exact.Route.Path)
fmt.Println("wild:", ok2, wild.Route.ID, wild.Route.Path)
fmt.Println("miss:", ok3)
```

Output:

```text
exact: true 2 /blog/hello-world
wild: true 3 /blog/*
miss: false
```

### 4. Extracting and recomposing page template includes

```go
src := "{% include \"partials/header.html\" %}\n<main><h1>Hello</h1></main>\n{{ template \"partials/footer.html\" . }}"
extracted := websitelib.ExtractPageContent(src)
fmt.Println("leading:", extracted.LeadingInclude)
fmt.Println("trailing:", extracted.TrailingInclude)
fmt.Println("content:", extracted.Content)

recomposed := websitelib.ComposePageTemplate(extracted.LeadingInclude, "<main><h1>Updated</h1></main>", extracted.TrailingInclude)
fmt.Println("recomposed:")
fmt.Println(recomposed)
```

Output:

```text
leading: partials/header.html
trailing: partials/footer.html
content: <main><h1>Hello</h1></main>
recomposed:
{{ template "partials/header.html" . }}

<main><h1>Updated</h1></main>

{{ template "partials/footer.html" . }}
```

### 5. Splitting author CSS from theme styles

```go
src := "<style data-lariv-theme=\"base\">.theme{}</style>\n<style>.hero{color:red}</style>\n<section class=\"hero\">Hi</section>"
htmlPart, cssPart := websitelib.SplitContentStyles(src)
fmt.Println("html:", htmlPart)
fmt.Println("css:", cssPart)
fmt.Println("merged:")
fmt.Println(websitelib.MergeContentCSS(htmlPart, cssPart))
```

Output:

```text
html: <section class="hero">Hi</section>
css: .hero{color:red}
merged:
<style>
.hero{color:red}
</style>
<section class="hero">Hi</section>
```

### 6. Extracting builder header and footer fragments

```go
header := `<!DOCTYPE html><html><head><link rel="stylesheet" href="/site.css"></head><body><nav>Home</nav></body></html>`
footer := `<footer>Copyright</footer></body></html>`

frag := websitelib.BuilderHeaderFragment(header)
fmt.Println("head:", frag.HeadHTML)
fmt.Println("body:", frag.BodyHTML)
fmt.Println("footer:", websitelib.BuilderFooterFragment(footer))
```

Output:

```text
head: <link rel="stylesheet" href="/site.css">
body: <nav>Home</nav>
footer: <footer>Copyright</footer>
```

## Key Design Decisions

- **Three-tier `RouteCache` resolution**: `Match` checks exact normalized path first, then Postgres-compatible `ltree` path (only when `ValidLtreePath` is true — wildcards and `{param}` segments are excluded because `*`/`{}` are `lquery` syntax), and finally wildcard patterns sorted deterministically by ascending `DBRoute.ID`.
- **Reverse VNode invalidation**: `compileRoute` appends every discovered transitive VFS include to `CachedRoute.RefIDs`. `RouteCache.HandleNodeChange` (registered on `filesystem.on_change["lariv.website"]`) reloads only routes linked to the changed node, invalidates the cached Custom theme when its CSS/JS VNode changes, or runs `ReloadAll` when `ev.Subtree` is true.
- **Stub/request `FuncMap` parity**: `BaseTmpl` is pre-parsed once against `templateStubFuncs` and cloned per request (`BaseTmpl.Clone().Funcs(requestTemplateFuncs(...))`). Every key in `requestTemplateFuncs` mirrors `templateStubFuncs` so Go's template engine replaces stubs cleanly without re-parsing on every hit.
- **Legacy `lariv-rs` template compatibility**: `rewriteLegacyIncludes` converts standalone `{% include "path" %}` lines into `{{ template "path" . }}` during compilation, and `compileRoute` performs up to 16 iterative passes to resolve transitive includes against explicit references and 6 VFS candidate paths.
- **Fault-tolerant `path_to_ltree`**: The SQL `website.path_to_ltree(text)` function wraps conversion in `EXCEPTION WHEN OTHERS` and returns `'root'::public.ltree` so wildcard or punctuated route paths never fail `INSERT`/`UPDATE` on the stored generated `ltree_path` column.
- **Home route replacement & fallback chain**: `installRoutes` uses `httplib.Replace` on `GET /{$}` and preserves any prior handler. `handleHome` prefers an active `/` `DBRoute`, then delegates to the prior handler, and finally redirects logged-in users to `dashboard.launchpad` or anonymous users to `users.login`.
- **Status-preserving fragment rendering**: `renderPage` delegates HTTP 200 responses to `httplib.HTMLFragHandler`, but renders non-200 responses directly so validation status codes (e.g., 422 on invalid Lucene queries or forms) are preserved. `page.Modal` is enabled only for `GET` partial requests.
- **Builder theme asset isolation**: `SplitContentStyles` discards `<style data-lariv-theme>` tags so theme CSS is never duplicated as author CSS inside GrapesJS, while `BuilderDocument` escapes `</` as `<\/` inside the inline `data-grapejs-config` script tag.
- **Query body isolation on list view**: `routeQueryValues` reads up to `10 MiB` of multipart form fields on RFC 10008 `QUERY` requests when non-empty, falling back to URL query parameters.
- **Teardown symmetry**: `ProvideWebsitePhase.End` deletes the entire `"website"` bus namespace from `core.App`.
