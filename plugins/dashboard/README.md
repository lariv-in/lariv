# `lariv.dashboard`

`lariv.dashboard` (`v0.0.1`, fingerprint `cd33d91e-9170-4796-9cd0-7f71a9b6dd3e`) provides the post-login launchpad page, role-filtered app tile grid (`<lariv-app-grid>`), root redirect (`GET /{$}`), and relocates `lariv.users` routes under `/dashboard`.

## Lifecycle & Dependencies

```mermaid
flowchart TD
    HT["lariv.html_template"]
    HS["lariv.http_server<br/>(provide_routes, provide_html_frags)"]
    WC["lariv.web_components<br/>(provide_web_components)"]
    US["lariv.users<br/>(lariv.users.register)"]

    P["Provide: lariv.dashboard.provide<br/>(seeds dashboard.apps)"]
    R["Register: lariv.dashboard.register<br/>(Install)"]

    P --> R
    HS --> R
    WC --> R
    US --> R
    HT -.->|"plugin dep"| R

    R --> I1["RelocateOwner(users, /dashboard)"]
    I1 --> I2["Mount /, /dashboard, /nav/dashboard"]
    I2 --> I3["Set users.home = dashboard.launchpad key"]
    I3 --> I4["Register lariv-app-grid + HTML fragments"]
```

- **Plugin dependencies**: `lariv.html_template` (`69594f49-91ea-45f2-8a28-a11051d81810`), `lariv.http_server` (`13d02b15-5b90-45f4-9530-8531cd408486`), `lariv.web_components` (`d9e07f18-cbd7-4018-88a7-45b66b7ff49c`), `lariv.users` (`7edd2810-b778-4441-84b1-d25c3b25ea47`).
- **Phase dependencies** (`lariv.dashboard.register`): `ProvideAppsPhaseMeta`, `httpserverlib.ProvideRoutesPhaseMeta`, `httpserverlib.ProvideHTMLFragsPhaseMeta`, `webcomponentslib.ProvideWebComponentsPhaseMeta`, and `lariv.users.register` (`22f0d38c-d4e7-4bdc-a506-8bfd0fd8534b`).

## Bus Keys

| Bus Key | Go Type | Stage | Purpose |
| --- | --- | --- | --- |
| `dashboard.apps` | `*map[string]any` | Provide (write) / End (delete) | Launchpad tile catalog; downstream apps store `AppTile` values at `dashboard.apps.<key>` |
| `users.home` | `string` | Register (write) | Overwritten with the `dashboard.launchpad` route key (`"GET /dashboard"`) |
| `users.guards.auth` | `func(*core.App, http.Handler) http.Handler` | Request-time read | Auth guard wrapping `/dashboard` and `/nav/dashboard` |
| `users.guards.optional_auth` | `func(*core.App, http.Handler) http.Handler` | Request-time read | Optional-auth guard wrapping `/{$}` |
| `users.current_role` | `func(context.Context) (string, bool, bool)` | Request-time read | Returns `(role, superuser, loggedIn)` for filtering tiles and redirects |

## Surface Area

### HTTP Routes (owner: `"dashboard"`)

| Route Name | Method & Path | Guard | Behavior |
| --- | --- | --- | --- |
| `home` | `GET /{$}` | `optional_auth` | 303 redirect to `dashboard.launchpad` if logged in, else `users.login` (relocated under `/dashboard`) |
| `launchpad` | `GET /dashboard` | `auth` | Renders full HTML document fragment `lariv.dashboard.document` |
| `launchpad_nav` | `GET /nav/dashboard` | `auth` | Renders nav partial fragment `lariv.dashboard.nav` |

### HTML Fragments & Web Component

- `lariv.dashboard.document` — full document shell with `<lariv-layout-topbar>`, `webcomponents.TopbarButtons(app)`, and child fragment `lariv.dashboard.apps`.
- `lariv.dashboard.nav` — nav partial wrapping `lariv.dashboard.apps` with `data-lariv-title`.
- `lariv.dashboard.apps` — `<lariv-app-grid>` rendering visible tiles via `<lariv-icon>` (no inline `<svg>`), or `"No apps are available yet."`.
- Web component: `lariv-app-grid` (embedded from `lib/js/lariv-app-grid.js`).
- `plugins/dashboard/lib/fragments`: `PageView`, `AppsView`, `Tile`, `Child`, `Fail`, plus generated templ components `Page`, `Nav`, `Apps`, and `LaunchpadButton`.

### Exported Go API (`plugins/dashboard/lib`)

- **Tile catalog**: `PluginType` (`PluginTypeApp`, `PluginTypeAddon`), `AppTile`, `GrantTileRole(app, key, role)`.
- **Lifecycle**: `GetPlugin`, `ProvideAppsPhaseMeta`, `RegisterPhaseMeta`, `ProvideAppsPhase`, `RegisterPhase`, `Install`.

## Examples

Focused snippets below have verified, runnable counterparts in [lib/example_test.go](./lib/example_test.go).

### 1. Registering an `AppTile` and granting an additional role

```go
app := &core.App{}
_ = dashboardlib.ProvideAppsPhase{}.Begin(app)

tile := dashboardlib.AppTile{
	Key:         "crm",
	VerboseName: "CRM",
	Route:       "GET /crm/leads",
	Icon:        "users",
	Type:        dashboardlib.PluginTypeApp,
	Roles:       []string{"sales"},
}
app.SetItem(tile, "dashboard", "apps", tile.Key)

_ = dashboardlib.GrantTileRole(app, "crm", "manager")
_ = dashboardlib.GrantTileRole(app, "crm", "sales") // duplicate is ignored

updated, _ := app.GetItem[dashboardlib.AppTile]("dashboard", "apps", "crm")
fmt.Println("roles:", updated.Roles)
```

Output:

```text
roles: [sales manager]
```

### 2. Per-role launch route overrides

```go
tile := dashboardlib.AppTile{
	Key:         "import",
	VerboseName: "Import",
	Route:       "GET /import",
	Type:        dashboardlib.PluginTypeApp,
	Roles:       []string{"admin", "accountant"},
	RoleRoutes:  map[string]string{"accountant": "GET /import/export"},
}
fmt.Printf("type=%d default=%s accountant=%s\n",
	tile.Type, tile.Route, tile.RoleRoutes["accountant"])
```

Output:

```text
type=1 default=GET /import accountant=GET /import/export
```

## Key Design Decisions

- **No Go import of `lariv.users`**: `dashboard` resolves `users.guards.auth`, `users.guards.optional_auth`, and `users.current_role` from the bus at route/render time using matching function type aliases (`guard`, `roleFunc`).
- **Route keys, never raw URLs**: `AppTile.Route`, `AppTile.RoleRoutes` values, and `users.home` store `http_server` routes-map keys (such as `"GET /crm/leads"`) so links survive `RelocateOwner`.
- **Zero-value `PluginType` stays hidden**: `PluginTypeApp` starts at `iota + 1`, so an unset `Type` is never rendered on the grid. Only `PluginTypeApp` tiles appear; `PluginTypeAddon` tiles remain hidden.
- **Role visibility & sort order**: An empty `AppTile.Roles` list restricts the tile to superusers. Superusers always see every `PluginTypeApp` tile. Visible tiles are sorted by `VerboseName`, breaking ties by `Key`.
- **Icons go through `<lariv-icon>`**: `apps.templ` intentionally avoids inline `<svg>` elements.
- **Unwired topbar button helper**: `installTopbarButton` and `renderLaunchpadButton` in `lib/topbar.go` (fragment `lariv.dashboard.launchpad_button`, topbar key `dashboard.launchpad`) exist in the package but are not currently called by `Install`.
