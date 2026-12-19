# `lariv.location`

`lariv.location` (`v0.0.1`, fingerprint `fb7ab302-afcf-43ad-90a0-5cda1c5bc8f3`) registers the `<lariv-location-button>` web component and pins a geolocation permission button to the topbar for signed-in users.

## Lifecycle & Dependencies

```mermaid
flowchart TD
    HT["lariv.html_template"]
    HS["lariv.http_server (provide_routes, provide_html_frags)"]
    WC["lariv.web_components (provide_web_components, register_routes)"]
    US["lariv.users (lariv.users.register)"]

    P["Provide: lariv.location.provide (RegisterComponents)"]
    R["Register: lariv.location.register (Install)"]

    P --> R
    HS --> R
    WC --> R
    US --> R
    HT -.->|"plugin dep"| R

    R --> F["Register html_frags 'lariv.location.button'"]
    F --> T["Add topbar button 'location.permission' (Order 50)"]
```

- **Plugin dependencies**: `lariv.html_template` (`69594f49-91ea-45f2-8a28-a11051d81810`), `lariv.http_server` (`13d02b15-5b90-45f4-9530-8531cd408486`), `lariv.web_components` (`d9e07f18-cbd7-4018-88a7-45b66b7ff49c`), `lariv.users` (`7edd2810-b778-4441-84b1-d25c3b25ea47`).
- **Phase dependencies** (`lariv.location.register`): `ProvidePhaseMeta`, `httpserverlib.ProvideRoutesPhaseMeta`, `httpserverlib.ProvideHTMLFragsPhaseMeta`, `webcomponentslib.ProvideWebComponentsPhaseMeta`, `webcomponentslib.RegisterWebComponentsRoutePhaseMeta`, and `userslib.RegisterPhaseMeta`.
- `lariv.location.provide` declares no explicit phase dependencies in `GetPlugin()`.

## Bus Keys

| Bus Key | Go Type | Stage | Purpose |
| --- | --- | --- | --- |
| `web_components` | `*map[string]webcomponents.Component` | Provide (write) | Registers `"lariv-location-button"` via `webcomponents.Register` |
| `html_frags` | `*map[string]httplib.HTMLFrag` | Register (write) | Registers `"lariv.location.button"` via `httplib.Register` |
| `topbar_buttons` | `*[]webcomponents.TopbarButton` | Register (write) | Adds `"location.permission"` (`Order: 50`, `Fragment: "lariv.location.button"`) via `webcomponents.AddTopbarButton` |
| `users.current_user` | `func(context.Context) (int64, string, bool, bool)` | Request-time read | Returns `(userID, role, superuser, ok)`; button renders only when `ok && userID != 0` |

## Surface Area

### HTML Fragment & Topbar Entry

- Fragment `lariv.location.button` — renders `fragments.Button()` (`<lariv-location-button hidden></lariv-location-button>`) for signed-in users, or `nil` for guests or when `users.current_user` is absent.
- Topbar button `location.permission` — pinned at `Order: 50` (after `notifications.permission` at `Order: 40`).

### Web Component & DOM Event

- Custom element `lariv-location-button` (embedded from `lib/js/lariv-location-button.js`), extending `LarivButtonSubmit` from `./lariv-button-submit.js`.
  - Default attributes: `shape="square"`, `size="sm"`, `icon="map-pin"`, `aria-label="Enable location"`.
  - Checks `navigator.permissions.query({ name: "geolocation" })` and un-hides itself only when permission state is `"prompt"`.
  - Watches the `change` event on the permission status object and re-syncs visibility.
  - On click, fires two concurrent `navigator.geolocation.getCurrentPosition` calls:
    - coarse: `{ enableHighAccuracy: false, maximumAge: 300000, timeout: 10000 }`
    - fine: `{ enableHighAccuracy: true, maximumAge: 0, timeout: 20000 }`
  - Each accuracy result maps success to `"granted"`, error code `1` to `"denied"`, and any other error to `"error"`.
- Dispatches `lariv:location-permission` on `document` with:
  - `detail.permission`: `"granted"` if either call succeeded, else `"denied"` if either was denied, else `"prompt"`.
  - `detail.coarse`: `"granted" | "denied" | "error"`.
  - `detail.fine`: `"granted" | "denied" | "error"`.

### Exported Go API (`plugins/location/lib` & `plugins/location/lib/fragments`)

- **Lifecycle**: `GetPlugin`, `ProvidePhaseMeta`, `RegisterPhaseMeta`, `ProvidePhase`, `RegisterPhase`.
- **Setup**: `RegisterComponents(app)`, `Install(app)`.
- **Fragments**: `fragments.Button()` (generated from `button.templ`).

## Examples

The snippet below has a verified, runnable counterpart in [lib/example_test.go](./lib/example_test.go).

```go
app := &core.App{}
_ = httplib.ProvideHTMLFragsPhase{}.Begin(app)
app.SetItem(&map[string]webcomponents.Component{}, "web_components")
webcomponents.SeedTopbarButtons(app)

_ = locationlib.RegisterComponents(app)
_ = locationlib.Install(app)

app.SetItem(func(context.Context) (int64, string, bool, bool) {
	return 7, "member", false, true
}, "users", "current_user")

var signedIn bytes.Buffer
_ = webcomponents.TopbarButtons(app).Render(httplib.ContextWithApp(context.Background(), app), &signedIn)

app.SetItem(func(context.Context) (int64, string, bool, bool) {
	return 0, "", false, false
}, "users", "current_user")

var guest bytes.Buffer
_ = webcomponents.TopbarButtons(app).Render(httplib.ContextWithApp(context.Background(), app), &guest)

reg, _ := webcomponents.FromApp(app)
_, hasComponent := reg["lariv-location-button"]
fmt.Println("component:", hasComponent)
fmt.Println("signed-in:", signedIn.String())
fmt.Println("guest:", guest.String() == "")
```

Output:

```text
component: true
signed-in: <lariv-location-button hidden></lariv-location-button>
guest: true
```

## Key Design Decisions

- **Hidden by default to avoid flash**: `button.templ` renders `<lariv-location-button hidden></lariv-location-button>`; client-side `sync()` reveals it only when Geolocation is supported and permission state is `"prompt"`.
- **Single-prompt dual accuracy probe**: Both coarse and fine `getCurrentPosition` calls run in parallel via `Promise.all`, so browsers display one prompt while downstream listeners (such as HR attendance) learn whether coarse and fine accuracy individually succeeded.
- **No runtime Go dependency on `lariv.users`**: `signedIn` reads `users.current_user` from the bus using the function signature `func(context.Context) (int64, string, bool, bool)`.
- **Implicit `Provide` ordering**: `ProvidePhase.Begin` calls `webcomponents.Register`, which requires `web_components` to be seeded by `lariv.web_components`'s Provide phase, even though `Provide` in `plugin.go` does not list `webcomponentslib.ProvideWebComponentsPhaseMeta` as a dependency.
- **Non-destructive `End`**: Both `ProvidePhase.End` and `RegisterPhase.End` are no-ops and leave bus entries intact.
