# `lariv.hr_attendance`

`lariv.hr_attendance` (`v0.0.1`, fingerprint `78a8bf88-c55b-433d-9be0-a1357b04fe29`) provides employee punch-in/punch-out attendance tracking with optional PostGIS geolocation coordinates, CRUD management screens over `hr.hr_attendances`, a `<lariv-attendance-punch>` web component, and a background auto-timeout worker that closes expired open punches.

## Lifecycle & Dependencies

`lariv.hr_attendance` declares a single `Register` phase (`RegisterPhaseMeta`, `lariv.hr_attendance.register`, fingerprint `06c882c2-1d06-49c3-851a-cba84ead4802`) with no `Provide` or teardown work (`RegisterPhase.End` is a no-op).

```mermaid
flowchart LR
    subgraph External["External Plugin Phases"]
        PG["lariv.pgdb<br/>(provide, register_config)"]
        MG["lariv.migration<br/>(provide)"]
        HS["lariv.http_server<br/>(provide_routes, provide_html_frags)"]
        WC["lariv.web_components<br/>(provide, register_route)"]
        US["lariv.users<br/>(register)"]
        DB["lariv.dashboard<br/>(provide_apps, register)"]
        HR["lariv.hr<br/>(provide, register)"]
        LOC["lariv.location<br/>(provide, register)"]
    end

    subgraph R["Register"]
        AR["lariv.hr_attendance.register<br/>(Install)"]
        COMP["lariv-attendance-punch<br/>web component"]
        FR["3 html_frags<br/>(document, nav, body)"]
        RT["11 route specs / 22 routes"]
        NAV["sidebar item +<br/>dashboard addon tile"]
        WK["startup hook:<br/>auto-timeout worker"]
    end

    HOL["lariv.hr_holidays<br/>(optional bus lookup)"]

    PG --> AR
    MG --> AR
    HS --> AR
    WC --> AR
    US --> AR
    DB --> AR
    HR --> AR
    LOC --> AR
    AR --> COMP --> FR --> RT --> NAV --> WK
    HOL -. "effective_schedule" .-> WK
```

Plugin dependencies (`GetPlugin().Dependencies`):

| Dependency | Version | Fingerprint |
| --- | --- | --- |
| `lariv.html_template` | `v0.0.1` | `69594f49-91ea-45f2-8a28-a11051d81810` |
| `lariv.pgdb` | `v0.0.1` | `cd31135f-df64-4153-bdba-e6b7046de967` |
| `lariv.migration` | `v0.0.1` | `4cbeb23e-f98f-4e8c-9452-d5fdb8062881` |
| `lariv.http_server` | `v0.0.1` | `13d02b15-5b90-45f4-9530-8531cd408486` |
| `lariv.web_components` | `v0.0.1` | `d9e07f18-cbd7-4018-88a7-45b66b7ff49c` |
| `lariv.users` | `v0.0.1` | `7edd2810-b778-4441-84b1-d25c3b25ea47` |
| `lariv.dashboard` | `v0.0.1` | `cd33d91e-9170-4796-9cd0-7f71a9b6dd3e` |
| `lariv.hr` | `v0.0.1` | `d8021f80-2c78-4979-b5a1-716ab84d74f1` |
| `lariv.location` | `v0.0.1` | `fb7ab302-afcf-43ad-90a0-5cda1c5bc8f3` |

`RegisterPhaseMeta` depends on `pgdblib.{ProvidePgDBPhaseMeta,RegisterPgDBConfigPhaseMeta}`, `migrationlib.ProvideMigrationPhaseMeta`, `httpserverlib.{ProvideRoutesPhaseMeta,ProvideHTMLFragsPhaseMeta}`, `webcomponentslib.{ProvideWebComponentsPhaseMeta,RegisterWebComponentsRoutePhaseMeta}`, `userslib.RegisterPhaseMeta`, `dashboardlib.{ProvideAppsPhaseMeta,RegisterPhaseMeta}`, `hrlib.{ProvidePhaseMeta,RegisterPhaseMeta}`, and `locationlib.{ProvidePhaseMeta,RegisterPhaseMeta}`.

`worker.go` imports `plugins/hr_holidays/lib` solely for the `hrholidays.EffectiveScheduleFunc` type and looks up `hr_holidays.services.effective_schedule` optionally at runtime without declaring `lariv.hr_holidays` as a plugin dependency.

## Bus Keys

| Key Path | Go Type | Access | Purpose |
| --- | --- | --- | --- |
| `db.pg` | `*pgxpool.Pool` | Read (request/worker time) | Shared PostgreSQL pool querying `hr.hr_attendances`, `users.users`, and fallback `hr.hr_preferences`. |
| `users.guards.auth` | `func(*core.App, http.Handler) http.Handler` | Read (route build) | Authentication guard wrapping every route. |
| `users.current_user` | `func(context.Context) (int64, string, bool, bool)` | Read (punch time) | Resolves the effective user ID passed to `punch_in` / `punch_out`. |
| `users.allowlists` | via `users.SetAllowlist` | Mutated (Register) | Initializes `AllowView` (`"hr_attendance.view"`) and `AllowMutate` (`"hr_attendance.mutate"`) empty (fail-closed). |
| `hr.services.punch_in` | `func(context.Context, int64, *hr.LocationPoint) (hr.Attendance, error)` | Read (request time) | Opens a new attendance row with optional coordinates. |
| `hr.services.punch_out` | `func(context.Context, int64, *hr.LocationPoint) (hr.Attendance, error)` | Read (request time) | Closes the active attendance row with optional coordinates. |
| `hr.services.get_preferences` | `hr.GetPreferencesFunc` | Read (list/worker time) | Reads global `ShiftDuration` for auto-timeout and banner countdown. |
| `hr_holidays.services.effective_schedule` | `hrholidays.EffectiveScheduleFunc` | Read (optional, worker time) | Overrides global auto-timeout per user when `AutoTimeout > 0`. |
| `hr.sidebar_items.attendance` | `hr.SidebarItem` | Written (Register) | Adds `"Attendance"` (`Section: "attendance"`, `Order: 40`, `Icon: "clock"`, `Allow: AllowView`). |
| `dashboard.apps.p_hr_attendance` | `dashboard.AppTile` | Written (Register) | Adds `"Attendance"` launchpad addon tile (`Type: dashboard.PluginTypeAddon`). |
| `web_components` | `*map[string]webcomponents.Component` | Mutated (Register) | Registers `lariv-attendance-punch`. |
| `html_frags` | `*map[string]httplib.HTMLFrag` | Mutated (Register) | Registers `FragDocument`, `FragNav`, and `FragBody`. |
| `routes` | `*map[string]core.AppGetter[httplib.Route]` | Mutated (Register) | Mounts 11 route specs (22 total handlers). |

## Surface Area

### HTTP Routes (`routeOwner = "hr_attendance"`)

`Install` mounts **11 route specs** (**22 total routes**: 5 `GET` × 3 including `_partial` and `_nav`, 1 `QUERY` × 2 including `_partial`, and 5 `POST`). Every route requires `users.guards.auth` plus `actor.Superuser || hr.Allowed(a, allow, actor.Role)`.

| Route Name | Method | Path | Allowlist |
| --- | --- | --- | --- |
| `list` / `list_query` | `GET` / `QUERY` | `/dashboard/hr/attendances` | `AllowView` (`hr_attendance.view`) |
| `create` / `create_submit` | `GET` / `POST` | `/dashboard/hr/attendances/create` | `AllowMutate` (`hr_attendance.mutate`) |
| `punch_in` | `POST` | `/dashboard/hr/attendances/punch-in` | `AllowView` (`hr_attendance.view`) |
| `punch_out` | `POST` | `/dashboard/hr/attendances/punch-out` | `AllowView` (`hr_attendance.view`) |
| `detail` | `GET` | `/dashboard/hr/attendances/{id}` | `AllowView` (`hr_attendance.view`) |
| `edit` / `edit_submit` | `GET` / `POST` | `/dashboard/hr/attendances/{id}/edit` | `AllowMutate` (`hr_attendance.mutate`) |
| `delete` / `delete_submit` | `GET` / `POST` | `/dashboard/hr/attendances/{id}/delete` | `AllowMutate` (`hr_attendance.mutate`) |

### Models, Migrations & Background Worker

- **Models / Migrations**: None owned by `lariv.hr_attendance`. Handlers and the worker operate directly on `hr.hr_attendances` (owned by `lariv.hr`) with PostGIS `public.geography` columns (`started_position`, `ended_position`, SRID 4326) and join `users.users` for display names. Search uses `hr.AttendanceSearchModel()` via `hr.NewListSearch`.
- **Auto-timeout worker (`lib/worker.go`)**:
  - Registered via `httplib.RegisterServeStartup` during `Install` and guarded by `atomic.Bool` (`timeoutWorkerStarted`) so only one goroutine starts per process.
  - Polls every `1 * time.Minute` (`attendanceTimeoutPollInterval`).
  - For each open row (`ended_at IS NULL`), resolves timeout from `hr_holidays.services.effective_schedule` (if present and `AutoTimeout > 0`), else `loadShiftDuration` (`hr.services.get_preferences`, falling back to `SELECT shift_duration FROM hr.hr_preferences WHERE id = 1` only when the service is absent).
  - Updates rows where `started_at + timeout <= now` using `AND ended_at IS NULL` to avoid racing with concurrent punch-out requests.

### Services & Exported API

- **Allowlists**: `AllowView` (`"hr_attendance.view"`), `AllowMutate` (`"hr_attendance.mutate"`).
- **Lifecycle**: `GetPlugin`, `RegisterPhaseMeta`, `RegisterPhase`, `Install`.

### Web Components & Fragments

- **Web component**: `lariv-attendance-punch` (embedded `lib/js/lariv-attendance-punch.js`), which attaches browser geolocation coordinates to punch forms and listens for `lariv:location-permission`.
- **Registered HTML fragments** (`plugins/hr_attendance/lib/fragments`):
  - `FragDocument` (`"lariv.hr_attendance.document"`) — `Shell`
  - `FragNav` (`"lariv.hr_attendance.nav"`) — `Nav`
  - `FragBody` (`"lariv.hr_attendance.body"`) — `Body`
- **Templ components & helpers**: `Fail`, `Shell`, `Nav`, `Body`, `AttendanceList` (with punch row, active/disabled states, open-punch banner, and JS countdown timer), `AttendanceTableForm` (column picker defaulting to `id,user,started_at,ended_at`), `AttendanceDetail`, `AttendanceForm`, `PunchForm`, `DeleteConfirm`, `WithPage`, `PageFrom`, and view structs (`Page`, `UserOption`, `AttendanceRow`, `AttendanceColumn`, `AttendanceListView`, `AttendanceDetailView`, `AttendanceFormView`).

## Examples

All snippets below have verified, runnable counterparts in [lib/example_test.go](./lib/example_test.go) (no Postgres required).

### 1. Inspecting plugin metadata

```go
p := attendance.GetPlugin()
fmt.Println("name:", p.Name)
fmt.Println("version:", p.Version)
fmt.Println("fingerprint:", p.Fingerprint)
fmt.Println("dependencies:", len(p.Dependencies))
fmt.Println("register:", p.Register[0].Name)
```

Output:

```text
name: lariv.hr_attendance
version: v0.0.1
fingerprint: 78a8bf88-c55b-433d-9be0-a1357b04fe29
dependencies: 9
register: lariv.hr_attendance.register
```

### 2. Installing components, fragments, routes, allowlists, and navigation

```go
app := &core.App{}
routes := map[string]core.AppGetter[httplib.Route]{}
app.SetItem(&routes, "routes")
frags := map[string]httplib.HTMLFrag{}
app.SetItem(&frags, "html_frags")
components := map[string]webcomponents.Component{}
app.SetItem(&components, "web_components")
apps := map[string]any{}
app.SetItem(&apps, "dashboard", "apps")
app.SetItem(func(_ *core.App, next http.Handler) http.Handler { return next }, "users", "guards", "auth")
_ = userslib.InstallRoleCatalog(app)
hr.SeedExtensions(app)

err := attendance.Install(app)
listPath, _ := httplib.Path(app, "hr_attendance", "list")
tile, _ := apps["p_hr_attendance"].(dashboard.AppTile)
item, hasSidebar := app.GetItem[hr.SidebarItem]("hr", "sidebar_items", "attendance")

fmt.Println("err:", err)
fmt.Println("routes:", len(routes))
fmt.Println("fragments:", len(frags))
fmt.Println("components:", len(components))
fmt.Println("list path:", listPath)
fmt.Println("sidebar:", hasSidebar, item.Label, item.Order)
fmt.Println("tile:", tile.Key, tile.VerboseName, tile.Type == dashboard.PluginTypeAddon)
fmt.Println("allow view admin/superuser:",
	userslib.Allowed(app, attendance.AllowView, userslib.RoleAdmin),
	userslib.Allowed(app, attendance.AllowView, userslib.RoleSuperuser))
```

Output:

```text
err: <nil>
routes: 22
fragments: 3
components: 1
list path: /dashboard/hr/attendances
sidebar: true Attendance 40
tile: p_hr_attendance Attendance true
allow view admin/superuser: false true
```

## Key Design Decisions

- **Fail-closed allowlists with row scoping**: Both `AllowView` and `AllowMutate` are seeded empty (superuser-only until granted). `list`, `detail`, and `editForm` restrict non-superusers to `user_id == actor.UserID`; `editSubmit` and `deleteSubmit` rely on the route-level `AllowMutate` guard without re-checking row ownership.
- **Inline punch error replacement**: When `hr.services.punch_in` or `punch_out` returns an error, `applyPunch` responds with HTTP `422` rendering only `PunchForm` (`<lariv-form>` root) so `<lariv-form>` replaces itself cleanly inside `<lariv-attendance-punch>` without nesting a second table.
- **PostGIS coordinate ordering & validation**: `parsePoint` requires both latitude (`[-90, 90]`) and longitude (`[-180, 180]`) or neither. `pointSQL` emits `ST_SetSRID(ST_MakePoint(lon, lat), 4326)::public.geography` (X=lon, Y=lat), and queries read them back with `ST_Y`/`ST_X`.
- **Single-instance auto-timeout worker**: `timeoutWorkerStarted` (`atomic.Bool`) guards against starting duplicate goroutines. Updates use `AND ended_at IS NULL` so an auto-timeout never overwrites a concurrent manual punch-out. The worker checks `hr_holidays.services.effective_schedule` per user first, whereas the list page's countdown banner uses only the global `loadShiftDuration`.
- **Multipart form parsing**: `parsePostForm` calls `r.ParseMultipartForm(1 << 20)` and ignores `http.ErrNotMultipart` because `<lariv-form>` submits `FormData` as multipart; URL-encoded POST bodies are not parsed by `r.ParseForm()` in this plugin.
- **Optional `lariv.hr_holidays` integration**: `worker.go` imports `plugins/hr_holidays/lib` only for the `EffectiveScheduleFunc` bus type so attendance works standalone when `lariv.hr_holidays` is not installed.
- **Status-preserving error rendering**: `renderPage` buffers non-200 HTML fragments before calling `w.WriteHeader(status)` and wraps in `<lariv-modal>` only on `GET` partial requests.
