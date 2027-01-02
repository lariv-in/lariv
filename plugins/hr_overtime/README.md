# `lariv.hr_overtime`

`lariv.hr_overtime` (`v0.0.1`, fingerprint `568fc6b5-71b1-4d3c-9967-7bc8c47aa5b0`) provides interval-based overtime calculation, the approval-gated overtime ledger queue (`hr_overtime.hr_overtime_entries`), base-salary INR payout summaries, legacy manual overtime applications (`hr.hr_overtime_*`), the employee overview page, the HR preferences addon, PostgreSQL migrations, guarded HTTP routes, and HTML fragments.

## Lifecycle & Dependencies

`lariv.hr_overtime` declares a single `Register` phase (`RegisterPhaseMeta`, `lariv.hr_overtime.register`, fingerprint `8b9ac2e1-f3f2-47fb-860c-037684e713b6`) with no `Provide` or `Run` phase (`RegisterPhase.End` is a no-op).

```mermaid
flowchart LR
    subgraph Deps["External Plugin Phases"]
        PG["lariv.pgdb<br/>(provide, register_config)"]
        MG["lariv.migration<br/>(provide)"]
        HS["lariv.http_server<br/>(provide_routes, provide_html_frags)"]
        WC["lariv.web_components<br/>(provide, register_route)"]
        US["lariv.users<br/>(register)"]
        DB["lariv.dashboard<br/>(provide_apps, register)"]
        HR["lariv.hr<br/>(provide, register)"]
    end

    subgraph Reg["Register Stage"]
        R["lariv.hr_overtime.register<br/>(Install)"]
    end

    subgraph Installed["Installed on core.App"]
        MIG["hr_overtime migrations<br/>(v1, v2)"]
        FR["3 HTML fragments<br/>(document, nav, body)"]
        PREF["hr.preferences_addons<br/>(overtime, order 50)"]
        WK["ServeStartup hook<br/>(1m DetectPendingOvertime)"]
        RT["87 routes<br/>(40 specs + _partial, _nav)"]
        UI["AllowView / AllowMutate,<br/>6 HR sidebar items,<br/>employee overview link,<br/>p_hr_overtime tile"]
    end

    PG --> R
    MG --> R
    HS --> R
    WC --> R
    US --> R
    DB --> R
    HR --> R
    R --> MIG --> FR --> PREF --> WK --> RT --> UI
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

`RegisterPhaseMeta` declares 12 phase dependencies: `pgdblib.ProvidePgDBPhaseMeta`, `pgdblib.RegisterPgDBConfigPhaseMeta`, `migrationlib.ProvideMigrationPhaseMeta`, `httpserverlib.ProvideRoutesPhaseMeta`, `httpserverlib.ProvideHTMLFragsPhaseMeta`, `webcomponentslib.ProvideWebComponentsPhaseMeta`, `webcomponentslib.RegisterWebComponentsRoutePhaseMeta`, `userslib.RegisterPhaseMeta`, `dashboardlib.ProvideAppsPhaseMeta`, `dashboardlib.RegisterPhaseMeta`, `hrlib.ProvidePhaseMeta`, and `hrlib.RegisterPhaseMeta`.

> **Note:** `plugins/hr_overtime/lib` also imports `plugins/hr_holidays/lib` and `plugins/hr_leaves/lib` directly for schedule resolution and CO journal helpers/fallback calls, though neither is listed in `GetPlugin().Dependencies`.

## Bus Keys

| Key Path | Go Type | Access | Purpose |
| --- | --- | --- | --- |
| `hr.sidebar_items.overtime` | `hr.SidebarItem` | Written (Register) | Registers a single flat sidebar link under section `"overtime"` (order `56`, `allow: AllowView`): `overtime` (`GET /dashboard/hr/overtime`). |
| `hr.employee_detail_links` | *(via `hr.RegisterEmployeeDetailLink`)* | Mutated (Register) | Adds `overtime` tab (`Order: 1`, `Title: "Overtime"`) linking to `employee_overtime` (`/dashboard/hr/employees/{id}/overtime`). |
| `hr_overtime.card_visibility_hooks` | `*map[string]any` | Seeded / Read | Per-user visibility hooks (`VisibilityHook`) for summary cards (`approved_ot`, `pending_ot`, `undertime`, `rejected_count`, `unpaid_leave_days`). |
| `hr_overtime.table_visibility_hooks` | `*map[string]any` | Seeded / Read | Per-user visibility hooks (`VisibilityHook`) for tables (`pending`, `approved`, `rejected`, `payouts`, `leaves`). |
| `hr.preferences_addons` | *(via `hr.RegisterPreferencesAddon`)* | Mutated (Register) | Adds `overtime` section (`Order: 50`, `Title: "Overtime"`) for `minimum_overtime` and `overtime_debounce`. |
| `dashboard.apps.p_hr_overtime` | `dashboard.AppTile` | Written (Register) | Addon tile (`Key: "p_hr_overtime"`, `VerboseName: "Overtime"`, `Icon: "briefcase"`, `Type: PluginTypeAddon`, `Route: "GET /dashboard/hr/overtime"`). |
| `users.allowlists` | `*allowlists` (via `users.SetAllowlist`) | Mutated (Register) | Initializes `AllowView` (`"hr_overtime.view"`) and `AllowMutate` (`"hr_overtime.mutate"`) to empty slices (superuser-only until granted). |
| `migrations` | `*migration.Registry` | Mutated (Register) | Adds `hr_overtime` migrations v1 (`create_hr_overtime`) and v2 (`add_overtime_entries_ledger`). |
| `routes` / `html_frags` | Registry maps | Mutated (Register) | Mounts 87 routes and registers 3 HTML fragments. |
| `db.pg` | `*pgxpool.Pool` | Read (request/worker time) | Shared PostgreSQL pool for queries, transactions, and the background detector. |
| `users.guards.auth` | `func(*core.App, http.Handler) http.Handler` | Read (route build) | Auth wrapper applied to every mounted route; falls back to pass-through if absent. |
| `users.current_user` | `func(context.Context) (int64, string, bool, bool)` | Read (request time) | Resolves the current actor via `hr.CurrentActor`. |
| `hr.services.get_employee` | `hr.GetEmployeeFunc` | Read (required by `employeeOverview`) | Loads the employee record for `/dashboard/hr/employees/{id}/overview`. |
| `hr_holidays.services.resolve_day` | `hrholidays.ResolveDayFunc` | Read (optional) | Resolves shift/holiday/OT multiplier per civil date; falls back to `hrholidays.ResolveDay`. |
| `hr_holidays.services.effective_schedule` | `hrholidays.EffectiveScheduleFunc` | Read (optional) | Resolves employee location and expected hours; falls back to `hrholidays.ResolveDay`. |
| `hr_leaves.services.credit_journal` | `hrleaves.CreditJournalFunc` | Read (optional) | Credits `hr.LeaveCO` on ledger approval; falls back to `hrleaves.CreditJournalByCode`. |
| `hr_leaves.services.delete_journal_entry` | `hrleaves.DeleteJournalEntryFunc` | Read (optional) | Removes linked CO journal entry on revoke; falls back to direct `DELETE`. |
| `hr_leaves.services.leave_balances` | `hrleaves.LeaveBalancesFunc` | Read (optional) | Loads leave balances for `employeeOverview`; falls back to `hrleaves.LoadLeaveBalances`. |

## Surface Area

### HTTP Routes (`routeOwner = "hr_overtime"`)

`Install` mounts **17 route specs** (**35 total routes** including `_partial` and `_nav` variants):

| Area | Route Paths | Allowlist |
| --- | --- | --- |
| Overtime Overview | `GET`/`QUERY` `/dashboard/hr/overtime` (supports `table=pending\|approved\|rejected\|payouts` partial refresh) | `hr_overtime.view` (`table=payouts` defaults to superuser / `hr_overtime.mutate`) |
| Approval Queue Reads | `GET` `/dashboard/hr/overtime/queue/{id}` | `hr_overtime.view` |
| Approval Queue Actions | `POST` `/dashboard/hr/overtime/queue/scan`, `GET`/`POST` `/dashboard/hr/overtime/queue/{bulk-approve,bulk-reject}`, `GET`/`POST` `/dashboard/hr/overtime/queue/{id}/{approve,reject,revoke}` | `hr_overtime.mutate` |
| Employee Overtime | `GET`/`QUERY` `/dashboard/hr/employees/{id}/overtime` (includes summary cards, overtime tables, payouts table, and leave balances table) | `hr_overtime.view` (+ `hr.AllowHrPeopleView`, self, or superuser) |
| Employee Rate Expression | `GET`/`POST` `/dashboard/hr/employees/{id}/overtime/rate-expression` | `hr_overtime.mutate` |

### Visibility Hooks (`visibility.go`)

Plugins can register per-user hooks to enable or disable individual summary cards and tables:

- `RegisterCardVisibilityHook(app, VisibilityHook{Key, Order, Visible})`
  - Card keys: `CardApprovedOT` (`"approved_ot"`), `CardPendingOT` (`"pending_ot"`), `CardUndertime` (`"undertime"`), `CardRejectedCount` (`"rejected_count"`), `CardUnpaidLeaveDays` (`"unpaid_leave_days"`).
  - Default: visible (`true`) for all `hr_overtime.view` users.
- `RegisterTableVisibilityHook(app, VisibilityHook{Key, Order, Visible})`
  - Table keys: `TablePending` (`"pending"`), `TableApproved` (`"approved"`), `TableRejected` (`"rejected"`), `TablePayouts` (`"payouts"`), `TableLeaves` (`"leaves"`, employee page only).
  - Default: `TablePayouts` is visible only to superusers and roles in `hr_overtime.mutate`; all other tables default to `true`.
- Returning `handled=false` abstains and keeps the default or previous hook result. Hooks run in `(Order, Key)` order.
- Direct `QUERY`/partial requests targeting a hidden table return `403 Forbidden`.
- In both the queue tables and the payouts summary table, monetary payout columns default to hidden (`Default: false`) so only overtime timings show by default; authorized users can enable amounts via the table headers column picker.

### Migrations & Schema (`hr_overtime`)

| Version | Name | Summary |
| --- | --- | --- |
| 1 | `create_hr_overtime` | Creates schema `hr_overtime`, `hr_overtime_preferences` (singleton `id = 1`: `minimum_overtime`, `overtime_debounce`), and `hr_employee_co_trackers` (1:1 per `hr.hr_employees`). `Down` drops both tables. |
| 2 | `add_overtime_entries_ledger` | Adds `co_hours_per_day` and `allow_half_co` columns to `hr_overtime_preferences`; creates `hr_overtime_entries` with unique index `(user_id, work_date)` and status index. `Down` drops `hr_overtime_entries` only (leaving the two added preference columns). |

### Exported API

- **Allowlists**: `AllowView` (`"hr_overtime.view"`), `AllowMutate` (`"hr_overtime.mutate"`).
- **Interval math (`co_calc.go`)**: `TimeInterval` (with `Duration`), `DebounceIntervals`, `SubtractIntervals`, `IntersectIntervals`, `UnionIntervals`, `TotalDuration`, `OvertimeMetrics`, `ComputeOvertimeMetrics`, `EvaluateCOLeaves`.
- **Approval-gated ledger (`ledger.go`)**: `DayOvertimeResult`, `ComputeDayOvertime`, `DetectPendingOvertime`, `ApproveOvertimeEntry`, `RejectOvertimeEntry`, `RevokeOvertimeEntry`.
- **Payouts (`payout.go`)**: `EmployeePayoutSummary`, `ComputeHourlyRateFromBase`, `FormatINR`, `LoadOvertimePayoutSummaries`.
- **Preferences (`preferences.go`)**: `OvertimePreferences`.
- **Lifecycle**: `GetPlugin`, `RegisterPhaseMeta`, `RegisterPhase`, `Install`.

### HTML Fragments (`plugins/hr_overtime/lib/fragments`)

Registers 3 HTML fragments: `FragDocument` (`"lariv.hr_overtime.document"`), `FragNav` (`"lariv.hr_overtime.nav"`), and `FragBody` (`"lariv.hr_overtime.body"`).

Components & helpers: `Shell`, `Nav`, `Body`, `Fail`, `OvertimeList`, `OvertimeDetail`, `OvertimeForm`, `ConfirmAction`, `OvertimePreferencesSection`, `EmployeeOverview`, `OvertimePayouts`, `OvertimeQueue`, `OvertimeEntryDetail`, `OvertimeEntryApproveForm`, `OvertimeEntryRejectForm`, `WithPage`, `PageFrom`, and view structs.

## Examples

All snippets below have verified, runnable counterparts in [lib/example_test.go](./lib/example_test.go) (no Postgres required).

### 1. Inspecting plugin metadata

```go
p := hrovertime.GetPlugin()
fmt.Println("name:", p.Name)
fmt.Println("version:", p.Version)
fmt.Println("fingerprint:", p.Fingerprint)
fmt.Println("dependencies:", len(p.Dependencies))
fmt.Println("register:", p.Register[0].Name)
```

Output:

```text
name: lariv.hr_overtime
version: v0.0.1
fingerprint: 568fc6b5-71b1-4d3c-9967-7bc8c47aa5b0
dependencies: 8
register: lariv.hr_overtime.register
```

### 2. Installing routes, fragments, allowlists, and dashboard tile

```go
app := &core.App{}
app.SetItem(&map[string]core.AppGetter[httplib.Route]{}, "routes")
app.SetItem(&map[string]httplib.HTMLFrag{}, "html_frags")
app.SetItem(&migration.Registry{}, "migrations")
app.SetItem(&map[string]any{}, "dashboard", "apps")
app.SetItem(func(_ *core.App, next http.Handler) http.Handler { return next }, "users", "guards", "auth")
_ = userslib.InstallRoleCatalog(app)

err := hrovertime.Install(app)
routes, _ := app.GetItem[*map[string]core.AppGetter[httplib.Route]]("routes")
frags, _ := app.GetItem[*map[string]httplib.HTMLFrag]("html_frags")
tile, _ := app.GetItem[dashboard.AppTile]("dashboard", "apps", "p_hr_overtime")

fmt.Println("err:", err)
fmt.Println("routes:", len(*routes))
fmt.Println("fragments:", len(*frags))
fmt.Println("tile:", tile.Key, tile.VerboseName, tile.Icon, tile.Route)
fmt.Println("view admin/superuser:",
	userslib.Allowed(app, hrovertime.AllowView, userslib.RoleAdmin),
	userslib.Allowed(app, hrovertime.AllowView, userslib.RoleSuperuser))
fmt.Println("mutate admin/superuser:",
	userslib.Allowed(app, hrovertime.AllowMutate, userslib.RoleAdmin),
	userslib.Allowed(app, hrovertime.AllowMutate, userslib.RoleSuperuser))
```

Output:

```text
err: <nil>
routes: 35
fragments: 3
tile: p_hr_overtime Overtime briefcase GET /dashboard/hr/overtime
view admin/superuser: false true
mutate admin/superuser: false true
```

### 3. Debouncing attendance intervals

```go
base := time.Date(2026, 1, 5, 0, 0, 0, 0, time.UTC)
ivs := []hrovertime.TimeInterval{
	{Start: base.Add(13 * time.Hour), End: base.Add(17 * time.Hour)},
	{Start: base.Add(9 * time.Hour), End: base.Add(12 * time.Hour)},
	{Start: base.Add(12*time.Hour + 10*time.Minute), End: base.Add(12*time.Hour + 50*time.Minute)},
	{Start: base.Add(18 * time.Hour), End: base.Add(20 * time.Hour)},
}
merged := hrovertime.DebounceIntervals(ivs, 15*time.Minute)
fmt.Println("count:", len(merged))
fmt.Println("total:", hrovertime.TotalDuration(merged))
```

Output:

```text
count: 2
total: 10h0m0s
```

### 4. Computing holiday overtime with multiplier and proposed CO

```go
day := hrholidays.ResolvedDay{
	DateKey:      "2026-12-08",
	DayType:      hrholidays.DayHoliday,
	IsWorkingDay: false,
	OTMultiplier: 2.0,
}
start := time.Date(2026, 12, 8, 9, 0, 0, 0, time.UTC)
att := []hrovertime.TimeInterval{
	{Start: start, End: start.Add(9*time.Hour + 30*time.Minute)},
}
res := hrovertime.ComputeDayOvertime(day, att, 2*time.Hour, 8*time.Hour)
fmt.Println("ot:", res.OvertimeDuration)
fmt.Println("weighted:", res.WeightedOvertime)
fmt.Println("proposed_co:", res.ProposedCO)
```

Output:

```text
ot: 8h0m0s
weighted: 16h0m0s
proposed_co: 1
```

### 5. Deriving hourly OT rate and formatting INR payouts

```go
salary := "21000"
base, rate := hrovertime.ComputeHourlyRateFromBase(&salary, nil, 8*time.Hour)
fmt.Printf("base: %.0f\n", base)
fmt.Printf("rate: %s/hr\n", hrovertime.FormatINR(rate))
fmt.Printf("16h payout: %s\n", hrovertime.FormatINR(16*rate))
```

Output:

```text
base: 21000
rate: ₹100.96/hr
16h payout: ₹1,615.38
```

## Key Design Decisions

- **Approval-gated ledger replaces automatic CO crediting**: `installCOWorker` uses a process-wide `atomic.Bool` (`coWorkerStarted`) to launch a single goroutine polling `DetectPendingOvertime` every minute. It upserts candidate entries as `pending` per `(user_id, work_date)` with `app.audit_disabled = 'true'`, updates only rows still in `status = 'pending'`, and deletes only stale pending rows so open detail URLs remain stable. Legacy `EvaluateCOLeaves` remains exported in `co_calc.go` (still passing `NULL` shift columns and crediting `hr.hr_leave_journal` directly) but is not invoked by the background worker.
- **Per-segment quantization and shift/excused-interval rules**: In `ComputeDayOvertime`, non-working days treat all debounced attendance minus `ExcusedIntervals` as overtime; working days count excused intervals inside `ExpectedShift` toward shift fulfillment (preventing undertime) but exclude them from overtime. Each contiguous outside-shift segment is floored independently to a multiple of `minOvertime`, dropping shorter segments. `WeightedOvertime` multiplies quantized overtime by `OTMultiplier` (defaulting `<= 0` to `1.0`), while `ProposedCO` uses integer floor division on unweighted `OvertimeDuration / expHours`.
- **Cross-plugin journal crediting on approval/revoke**: `ApproveOvertimeEntry` locks the ledger row (`FOR UPDATE`), verifies `status == "pending"`, rejects negative overrides, credits `hr.LeaveCO` via `hr_leaves.services.credit_journal` (falling back to `hrleaves.CreditJournalByCode`), and saves `journal_entry_id`. Because the credit runs via the service/pool outside the entry `tx`, a commit failure after crediting would leave an unlinked journal entry. `RevokeOvertimeEntry` deletes that entry and resets `approved_co = proposed_co` and `status = "pending"`.
- **Expression-based INR payout calculation**: `hr_overtime` reads each employee's salary structure from `hr_salary` (`basic_salary`, `gender`, `hourly_salary`, `daily_salary`, all row variables, plus `expected_hours` and math helpers `min`, `max`, `round`, `floor`, `ceil`, `abs`) and evaluates the effective `expr` formula (per-user override in `hr_overtime_user_settings.hourly_rate_expression`, falling back to `hr_overtime_preferences.hourly_rate_expression`, then `basic_salary / (26 * expected_hours)`). `FormatINR` applies Indian lakh/crore grouping with two decimal places and handles rounding carry (`frac == 100`).
- **Preferences addon scope**: `OvertimePreferences` and migration v2 include `co_hours_per_day` and `allow_half_co`, which `loadOvertimePreferences` reads, but `saveOvertimePreferences` and `OvertimePreferencesSection` currently persist and render only `minimum_overtime` (`overtime_minimum_time`) and `overtime_debounce` (`overtime_debounce_time`).
- **Manual application handler quirks**: Unlike `hr_leaves`, manual overtime `approveSubmit`, `rejectSubmit`, `revokeApprovalSubmit`, and `revokeRejectionSubmit` enforce `actorMayApprove` server-side even though mounted under `AllowView`. `editSubmit` does not check application status before updating, and `deleteSubmit` redirects to `path(app, "list", 0)` even though no route named `"list"` is registered in `routes` (producing an empty redirect path).
- **Queue sorting, column picking, and `QUERY` body priority**: `OvertimeQueue` supports Lucene search, toggleable columns (`payout` is non-sortable by header), multi-select bulk approve/reject for pending entries, and `requestValues` merging a bounded (`1 MiB`) `QUERY` body over URL query parameters.
- **Status-preserving 422 rendering**: `renderPage` enables `page.Modal` only on `GET` partial requests so validation errors stay inline inside `<lariv-form>` without nesting a second modal.
