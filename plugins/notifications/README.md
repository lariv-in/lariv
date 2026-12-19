# `lariv.notifications`

`lariv.notifications` (`v0.0.1`, fingerprint `3c0c3acd-4155-45ad-b103-a9d48569abaa`) registers the `<lariv-notifications-button>` web component and pins a browser Notification permission bell to the topbar for signed-in users.

## Lifecycle & Dependencies

```mermaid
flowchart TD
    HT["lariv.html_template"]
    HS["lariv.http_server (provide_routes, provide_html_frags)"]
    WC["lariv.web_components (provide_web_components, register_routes)"]
    US["lariv.users (lariv.users.register)"]

    P["Provide: lariv.notifications.provide (RegisterComponents)"]
    R["Register: lariv.notifications.register (Install)"]

    P --> R
    HS --> R
    WC --> R
    US --> R
    HT -.->|"plugin dep"| R

    R --> F["Register html_frags 'lariv.notifications.button'"]
    F --> T["Add topbar button 'notifications.permission' (Order 40)"]
```

- **Plugin dependencies**: `lariv.html_template` (`69594f49-91ea-45f2-8a28-a11051d81810`), `lariv.http_server` (`13d02b15-5b90-45f4-9530-8531cd408486`), `lariv.web_components` (`d9e07f18-cbd7-4018-88a7-45b66b7ff49c`), `lariv.users` (`7edd2810-b778-4441-84b1-d25c3b25ea47`).
- **Phase dependencies** (`lariv.notifications.register`): `ProvidePhaseMeta`, `httpserverlib.ProvideRoutesPhaseMeta`, `httpserverlib.ProvideHTMLFragsPhaseMeta`, `webcomponentslib.ProvideWebComponentsPhaseMeta`, `webcomponentslib.RegisterWebComponentsRoutePhaseMeta`, and `userslib.RegisterPhaseMeta`.
- `lariv.notifications.provide` declares no explicit phase dependencies in `GetPlugin()`.

## Bus Keys

| Bus Key | Go Type | Stage | Purpose |
| --- | --- | --- | --- |
| `web_components` | `*map[string]webcomponents.Component` | Provide (write) | Registers `"lariv-notifications-button"` via `webcomponents.Register` |
| `html_frags` | `*map[string]httplib.HTMLFrag` | Register (write) | Registers `"lariv.notifications.button"` via `httplib.Register` |
| `topbar_buttons` | `*[]webcomponents.TopbarButton` | Register (write) | Adds `"notifications.permission"` (`Order: 40`, `Fragment: "lariv.notifications.button"`) via `webcomponents.AddTopbarButton` |
| `users.current_user` | `func(context.Context) (int64, string, bool, bool)` | Request-time read | Returns `(userID, role, superuser, ok)`; button renders only when `ok && userID != 0` |

## Surface Area

### HTML Fragment & Topbar Entry

- Fragment `lariv.notifications.button` — renders `fragments.Button()` (`<lariv-notifications-button hidden></lariv-notifications-button>`) for signed-in users, or `nil` for guests or when `users.current_user` is absent.
- Topbar button `notifications.permission` — pinned at `Order: 40` (before `location.permission` at `Order: 50`).

### Web Component & DOM Event

- Custom element `lariv-notifications-button` (embedded from `lib/js/lariv-notifications-button.js`), extending `LarivButtonSubmit` from `./lariv-button-submit.js`.
  - Default attributes: `shape="square"`, `size="sm"`, `icon="bell"`, `aria-label="Enable notifications"`.
  - Un-hides itself only when `"Notification" in window && Notification.permission === "default"`.
  - On click, calls `await Notification.requestPermission()`. If the promise rejects, it returns without dispatching.
- Dispatches `lariv:notifications-permission` on `document` with `detail: { permission }` once `Notification.requestPermission()` resolves (for any returned state: `"granted"`, `"denied"`, or `"default"`), then re-syncs visibility.

### Exported Go API (`plugins/notifications/lib` & `plugins/notifications/lib/fragments`)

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

_ = notificationslib.RegisterComponents(app)
_ = notificationslib.Install(app)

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
_, hasComponent := reg["lariv-notifications-button"]
fmt.Println("component:", hasComponent)
fmt.Println("signed-in:", signedIn.String())
fmt.Println("guest:", guest.String() == "")
```

Output:

```text
component: true
signed-in: <lariv-notifications-button hidden></lariv-notifications-button>
guest: true
```

## Key Design Decisions

- **Hidden by default to avoid flash**: `button.templ` renders `<lariv-notifications-button hidden></lariv-notifications-button>`; client-side `sync()` reveals it only when the Notifications API is present and permission is `"default"`.
- **Event fires on any resolved answer**: Despite earlier wording in comments, `lariv:notifications-permission` is dispatched with `detail: { permission }` whenever `Notification.requestPermission()` resolves (whether `"granted"`, `"denied"`, or `"default"`), not solely on grant. Rejected calls are silently ignored.
- **No runtime Go dependency on `lariv.users`**: `signedIn` reads `users.current_user` from the bus using `func(context.Context) (int64, string, bool, bool)`.
- **No `permissions.query` watcher**: Unlike `lariv-location-button`, `lariv-notifications-button` only re-syncs in `connectedCallback()` and after `onClick()`.
- **Implicit `Provide` ordering**: `ProvidePhase.Begin` calls `webcomponents.Register`, which requires `web_components` to be seeded by `lariv.web_components`'s Provide phase, even though `Provide` in `plugin.go` does not list `webcomponentslib.ProvideWebComponentsPhaseMeta` as a dependency.
- **Non-destructive `End`**: Both `ProvidePhase.End` and `RegisterPhase.End` are no-ops and leave bus entries intact.
