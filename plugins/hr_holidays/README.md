# `lariv.hr_holidays`

`lariv.hr_holidays` (`v0.0.1`, fingerprint `d1700691-b58f-4c52-b1ac-0246219b02d1`) manages public/optional holidays, working-day overrides, global and per-user off-day/off-hour blocks, work schedules with weekly off days and overtime multipliers, two-step Indian public holiday ICS import, and the schedule resolution bus services consumed by sibling HR plugins.

## Lifecycle & Dependencies

`lariv.hr_holidays` declares a single `Register` phase (`RegisterPhaseMeta`, `lariv.hr_holidays.register`, fingerprint `53372b01-e8a0-4675-8ca2-565a300e2089`) with no `Provide` or teardown work (`RegisterPhase.End` is a no-op).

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
    end

    subgraph R["Register"]
        HRR["lariv.hr_holidays.register<br/>(Install)"]
        MI["migration v1<br/>(3 tables + legacy copy)"]
        SVC["3 bus services<br/>(resolve_day, resolve_range,<br/>effective_schedule)"]
        FR["3 html_frags<br/>(document, nav, body)"]
        RT["29 route specs / 64 routes"]
        NAV["3 sidebar items +<br/>dashboard addon tile"]
    end

    PG --> HRR
    MG --> HRR
    HS --> HRR
    WC --> HRR
    US --> HRR
    DB --> HRR
    HR --> HRR
    HRR --> MI --> SVC --> FR --> RT --> NAV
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

`RegisterPhaseMeta` depends on `pgdblib.{ProvidePgDBPhaseMeta,RegisterPgDBConfigPhaseMeta}`, `migrationlib.ProvideMigrationPhaseMeta`, `httpserverlib.{ProvideRoutesPhaseMeta,ProvideHTMLFragsPhaseMeta}`, `webcomponentslib.{ProvideWebComponentsPhaseMeta,RegisterWebComponentsRoutePhaseMeta}`, `userslib.RegisterPhaseMeta`, `dashboardlib.{ProvideAppsPhaseMeta,RegisterPhaseMeta}`, and `hrlib.{ProvidePhaseMeta,RegisterPhaseMeta}`.

## Bus Keys

| Key Path | Go Type | Access | Purpose |
| --- | --- | --- | --- |
| `db.pg` | `*pgxpool.Pool` | Read (request/service time) | Shared PostgreSQL pool for holidays, off blocks, work schedules, and employee schedule lookups. |
| `users.guards.auth` | `func(*core.App, http.Handler) http.Handler` | Read (route-resolution time) | Authentication guard wrapping every route. |
| `users.allowlists` | via `users.SetAllowlist` | Mutated (Register) | Initializes `AllowView`, `AllowMutate`, and `AllowImport` empty (fail-closed). |
| `hr_holidays.services.resolve_day` | `ResolveDayFunc` | Written (Register) | Resolves the effective `ResolvedDay` for one user on a civil date. |
| `hr_holidays.services.resolve_range` | `ResolveRangeFunc` | Written (Register) | Resolves every civil date in `[from, to]` (inclusive) for one user. |
| `hr_holidays.services.effective_schedule` | `EffectiveScheduleFunc` | Written (Register) | Returns the effective `WorkSchedule` for a user (employee override -> default -> hard-coded fallback). |
| `hr.sidebar_items.holidays` | `hr.SidebarItem` | Written (Register) | Adds `"Holidays"` (`Section: "holidays"`, `Order: 30`, `Allow: AllowView`). |
| `hr.sidebar_items.off_blocks` | `hr.SidebarItem` | Written (Register) | Adds `"Off Days & Hours"` (`Section: "holidays"`, `Order: 31`, `Allow: AllowView`). |
| `hr.sidebar_items.work_schedules` | `hr.SidebarItem` | Written (Register) | Adds `"Work Schedules"` (`Section: "holidays"`, `Order: 32`, `Allow: AllowView`). |
| `dashboard.apps.p_hr_holidays` | `dashboard.AppTile` | Written (Register) | Adds `"Calendar & Off Days"` launchpad addon tile (`Type: dashboard.PluginTypeAddon`). |
| `migrations` | `*migration.Registry` | Mutated (Register) | Registers `hr_holidays` migration v1 (`create_hr_holidays_calendar`). |
| `html_frags` | `*map[string]httplib.HTMLFrag` | Mutated (Register) | Registers `FragDocument`, `FragNav`, and `FragBody`. |
| `routes` | `*map[string]core.AppGetter[httplib.Route]` | Mutated (Register) | Mounts 29 route specs (64 total handlers). |

## Surface Area

### HTTP Routes (`routeOwner = "hr_holidays"`)

`Install` mounts **29 route specs** (**64 total routes**: 16 `GET` × 3 including `_partial` and `_nav`, 3 `QUERY` × 2 including `_partial`, and 10 `POST`). All routes require `users.guards.auth` plus `actor.Superuser || hr.Allowed(a, allow, actor.Role)`.

| Area | Paths (under `/dashboard/hr`) | Methods | Allowlists |
| --- | --- | --- | --- |
| Holidays | `/holidays`, `/holidays/create`, `/holidays/import`, `/holidays/{id}`, `/holidays/{id}/edit`, `/holidays/{id}/delete` | `GET`/`QUERY` list, `GET`/`POST` create/import/edit/delete, `GET` detail | `AllowView`, `AllowMutate`, `AllowImport` |
| Off Days & Hours | `/off-hours`, `/off-hours/create`, `/off-hours/{id}`, `/off-hours/{id}/edit`, `/off-hours/{id}/delete` | `GET`/`QUERY` list, `GET`/`POST` create/edit/delete, `GET` detail | `AllowView`, `AllowMutate` |
| Work Schedules | `/schedules`, `/schedules/create`, `/schedules/{id}`, `/schedules/{id}/edit`, `/schedules/{id}/delete` | `GET`/`QUERY` list, `GET`/`POST` create/edit/delete, `GET` detail | `AllowView`, `AllowMutate` |

### Models & Migrations

Schema migration registered under `"hr_holidays"`:

| Version | Name | Summary |
| --- | --- | --- |
| 1 | `create_hr_holidays_calendar` | Creates schema `hr_holidays` and tables `hr_work_schedules`, `hr_holidays` (index `idx_hr_holidays_cal_date`), and `hr_off_blocks` (`user_id` FK -> `users.users(id)` `ON DELETE CASCADE ON UPDATE CASCADE`, indexes `idx_hr_off_blocks_range` and `idx_hr_off_blocks_user_range`). Seeds a `'Default'` work schedule inheriting `shift_duration` and `default_timezone` from `hr.hr_preferences` (linking `default_schedule_id` if unset). Idempotently migrates existing rows from legacy `hr.hr_holidays`, `hr_off_days.hr_off_hours`, and `hr_off_days.hr_user_off_hours` tables when present and target tables are empty. |

`Down` drops `hr_off_blocks`, `hr_holidays`, and `hr_work_schedules`.

### Services & Exported API

Published under `hr_holidays.services.*`:

- `ResolveDayFunc` (`resolve_day`), `ResolveRangeFunc` (`resolve_range`), `EffectiveScheduleFunc` (`effective_schedule`).

Exported domain types, constants, and pure helpers:

- `DayType` (`DayWorking`, `DayWeekend`, `DayHoliday`, `DayOff`).
- Holiday kinds: `HolidayPublic` (`"public_holiday"`), `HolidayOptional` (`"optional_holiday"`), `HolidayWorkingOverride` (`"working_override"`).
- Off-block kinds: `OffBlockUnscheduled` (`"unscheduled_day_off"`), `OffBlockPaidOff` (`"paid_off"`).
- Structs & functions: `TimeInterval` (`.Duration()`), `WorkSchedule` (`.Location()`, `.IsWeeklyOff()`), `HolidayEvent`, `OffBlock`, `ResolvedDay`, `ResolveDayFromData`, `ResolveDay`, `ResolveRange`.
- Allowlists: `AllowView` (`"hr_holidays.view"`), `AllowMutate` (`"hr_holidays.mutate"`), `AllowImport` (`"hr_holidays.import"`).
- Lifecycle: `GetPlugin`, `RegisterPhaseMeta`, `RegisterPhase`, `Install`.

### HTML Fragments (`plugins/hr_holidays/lib/fragments`)

- **Registered HTML fragments**:
  - `FragDocument` (`"lariv.hr_holidays.document"`) — `Shell`
  - `FragNav` (`"lariv.hr_holidays.nav"`) — `Nav`
  - `FragBody` (`"lariv.hr_holidays.body"`) — `Body`
- **Templ components & helpers**: `Fail`, `Shell`, `Nav`, `Body`, `HolidayList`, `HolidayDetail`, `HolidayForm`, `HolidayImportForm`, `HolidayImportSelectForm`, `DeleteConfirm`, `OffBlockList`, `OffBlockDetail`, `OffBlockForm`, `WorkScheduleList`, `WorkScheduleDetail`, `WorkScheduleForm`, `WithPage`, `PageFrom`, and view structs (`Page`, `HolidayListView`, `HolidayRow`, `HolidayDetailView`, `ImportCandidate`, `UserOption`, `OffBlockRow`, `OffBlockListView`, `OffBlockDetailView`, `OffBlockFormView`, `WorkScheduleRow`, `WorkScheduleListView`, `WorkScheduleDetailView`, `WorkScheduleFormView`).

## Examples

All snippets below have verified, runnable counterparts in [lib/example_test.go](./lib/example_test.go) (no Postgres required).

### 1. Inspecting plugin metadata

```go
p := holidays.GetPlugin()
fmt.Println("name:", p.Name)
fmt.Println("version:", p.Version)
fmt.Println("fingerprint:", p.Fingerprint)
fmt.Println("dependencies:", len(p.Dependencies))
fmt.Println("register:", p.Register[0].Name)
```

Output:

```text
name: lariv.hr_holidays
version: v0.0.1
fingerprint: d1700691-b58f-4c52-b1ac-0246219b02d1
dependencies: 8
register: lariv.hr_holidays.register
```

### 2. Resolving working days, weekends, overrides, and excused intervals

```go
loc, _ := time.LoadLocation("Asia/Kolkata")
ws := time.Date(0, 1, 1, 9, 30, 0, 0, time.UTC)
we := time.Date(0, 1, 1, 18, 30, 0, 0, time.UTC)
exp := 8 * time.Hour

sched := holidays.WorkSchedule{
	Name:                "Standard",
	Timezone:            "Asia/Kolkata",
	WeeklyOffDays:       []int16{int16(time.Sunday)},
	WorkStart:           &ws,
	WorkEnd:             &we,
	ExpectedHours:       &exp,
	WeekendOTMultiplier: 1.5,
	HolidayOTMultiplier: 2.0,
}

mon := time.Date(2026, 12, 7, 10, 0, 0, 0, loc)
sun := time.Date(2026, 12, 6, 10, 0, 0, 0, loc)

rMon := holidays.ResolveDayFromData(mon, sched, nil, []holidays.OffBlock{
	{
		Kind:  holidays.OffBlockPaidOff,
		Start: time.Date(2026, 12, 7, 16, 30, 0, 0, loc),
		End:   time.Date(2026, 12, 7, 18, 30, 0, 0, loc),
	},
})
rSun := holidays.ResolveDayFromData(sun, sched, nil, nil)
rOverride := holidays.ResolveDayFromData(sun, sched, []holidays.HolidayEvent{
	{Date: "2026-12-06", Kind: holidays.HolidayWorkingOverride},
}, nil)

fmt.Println("mon:", rMon.DayType, rMon.IsWorkingDay, rMon.ExpectedHours, rMon.ExcusedIntervals[0].Duration())
fmt.Println("sun:", rSun.DayType, rSun.IsWorkingDay, rSun.OTMultiplier)
fmt.Println("sun override:", rOverride.DayType, rOverride.IsWorkingDay, rOverride.OTMultiplier)
```

Output:

```text
mon: working true 8h0m0s 2h0m0s
sun: weekend false 1.5
sun override: working true 1
```

### 3. Installing migrations, bus services, fragments, routes, and allowlists

```go
app := &core.App{}
routes := map[string]core.AppGetter[httplib.Route]{}
app.SetItem(&routes, "routes")
frags := map[string]httplib.HTMLFrag{}
app.SetItem(&frags, "html_frags")
app.SetItem(&migration.Registry{}, "migrations")
apps := map[string]any{}
app.SetItem(&apps, "dashboard", "apps")
app.SetItem(func(_ *core.App, next http.Handler) http.Handler { return next }, "users", "guards", "auth")
_ = userslib.InstallRoleCatalog(app)
hr.SeedExtensions(app)

err := holidays.Install(app)
_, hasDay := app.GetItem[holidays.ResolveDayFunc]("hr_holidays", "services", "resolve_day")
_, hasRange := app.GetItem[holidays.ResolveRangeFunc]("hr_holidays", "services", "resolve_range")
_, hasSched := app.GetItem[holidays.EffectiveScheduleFunc]("hr_holidays", "services", "effective_schedule")
tile, _ := apps["p_hr_holidays"].(dashboard.AppTile)

fmt.Println("err:", err)
fmt.Println("routes:", len(routes))
fmt.Println("fragments:", len(frags))
fmt.Println("services:", hasDay, hasRange, hasSched)
fmt.Println("tile:", tile.Key, tile.VerboseName, tile.Type == dashboard.PluginTypeAddon)
fmt.Println("allow view admin/superuser:",
	userslib.Allowed(app, holidays.AllowView, userslib.RoleAdmin),
	userslib.Allowed(app, holidays.AllowView, userslib.RoleSuperuser))
```

Output:

```text
err: <nil>
routes: 64
fragments: 3
services: true true true
tile: p_hr_holidays Calendar & Off Days true
allow view admin/superuser: false true
```

## Key Design Decisions

- **Deterministic calendar resolution precedence**: `ResolveDayFromData` evaluates weekly off days first, then calendar events (`HolidayWorkingOverride` restores `DayWorking` at `1.0x`; `HolidayPublic` sets `DayHoliday` with `HolidayOTMultiplier`; `HolidayOptional` leaves working status unchanged), and finally overlapping off blocks (`OffBlockUnscheduled` forces `DayOff`; `OffBlockPaidOff` clips into `ExcusedIntervals` without making the day non-working).
- **Overnight shift support**: `shiftWindowForCivilDate` rolls `work_end` forward by 24 hours whenever `work_end <= work_start`, and defaults `ExpectedHours` to the shift window duration if no explicit `expected_hours` is configured.
- **Schedule fallback chain**: `loadUserSchedule` checks `hr.hr_employees.schedule_id`, then the highest-priority row ordered by `is_default DESC, id ASC`, and finally a hard-coded `"Fallback"` schedule (`Asia/Kolkata`, Sunday off, `1.0x` multipliers).
- **Transactional default-schedule exclusivity**: Creating or editing a work schedule with `is_default = true` clears `is_default = false` on all other rows inside the same PostgreSQL transaction.
- **Idempotent legacy data migration**: Migration v1 copies rows from legacy `hr.hr_holidays`, `hr_off_days.hr_off_hours` (as global `user_id IS NULL`), and `hr_off_days.hr_user_off_hours` only if those tables exist and the corresponding `hr_holidays.*` tables are empty.
- **Two-step Indian holiday ICS import**: Step 1 fetches Google Calendar's public Indian holidays ICS (30s timeout, year `[2000, 2100]`), unfolds RFC 5545 lines, unescapes text, strips Google's boilerplate line, and pre-checks unimported `"public holiday"` rows. Step 2 (`step=confirm`) re-checks `date|title` keys and inserts selected entries as `public_holiday`.
- **Fail-closed allowlists**: `AllowView`, `AllowMutate`, and `AllowImport` are seeded empty, admitting only superusers until explicitly granted.
