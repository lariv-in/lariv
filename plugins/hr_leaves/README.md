# `lariv.hr_leaves`

`lariv.hr_leaves` (`v0.0.1`, fingerprint `550b5ca1-4378-428d-be64-9d3ea47fa47b`) provides leave application workflows, balance tracking via `hr_leaves.hr_leave_journal`, hardcoded leave categories (`casual`, `sick`, `privilege`, `co`, `lwp`), probation gating for privilege leave, working-day calculation backed by `hr_holidays`, automatic per-employee configurable accrual evaluation, PostgreSQL migrations (including legacy `hr.*` table migration), guarded HTTP routes, HTML fragments, and bus services consumed by sibling HR plugins such as `lariv.hr_overtime`.

## Lifecycle & Dependencies

`lariv.hr_leaves` declares a single `Register` phase (`RegisterPhaseMeta`, `lariv.hr_leaves.register`, fingerprint `5cfab62a-5624-4328-a6db-6b8d945f2ed7`) with no `Provide` or `Run` phase (`RegisterPhase.End` is a no-op).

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
        R["lariv.hr_leaves.register<br/>(Install)"]
    end

    subgraph Installed["Installed on core.App"]
        MIG["hr_leaves migrations<br/>(v1, v2, v3)"]
        SVC["hr_leaves.services.*<br/>(4 bus funcs)"]
        FR["3 HTML fragments<br/>(document, nav, body)"]
        RT["54 routes<br/>(25 specs + _partial, _nav)"]
        UI["AllowView / AllowMutate,<br/>3 HR sidebar items,<br/>Leave Allocation detail link,<br/>p_hr_leaves tile"]
        WK["ServeStartup hook<br/>(hourly EvaluateAccruals)"]
    end

    PG --> R
    MG --> R
    HS --> R
    WC --> R
    US --> R
    DB --> R
    HR --> R
    R --> MIG --> SVC --> FR --> RT --> UI --> WK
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

> **Note:** `plugins/hr_leaves/lib` also imports `plugins/hr_holidays/lib` for `ResolveRangeFunc`, `ResolvedDay`, and `ResolveRange`, though `lariv.hr_holidays` is not listed in `GetPlugin().Dependencies`.

## Bus Keys

| Key Path | Go Type | Access | Purpose |
| --- | --- | --- | --- |
| `hr_leaves.services.credit_journal` | `CreditJournalFunc` | Written (Register) | Appends a leave journal entry by leave type code via `CreditJournalByCode`. |
| `hr_leaves.services.delete_journal_entry` | `DeleteJournalEntryFunc` | Written (Register) | Deletes a row from `hr_leaves.hr_leave_journal` by ID. |
| `hr_leaves.services.leave_balances` | `LeaveBalancesFunc` | Written (Register) | Aggregates earned, used, net balances, and `IsPaid` per active leave type via `LoadLeaveBalances`. |
| `hr_leaves.services.unpaid_leave_days` | `UnpaidLeaveDaysFunc` | Written (Register) | Sums approved unpaid (e.g. `lwp`) leave days (all-time when bounds are zero, or clipped to `[from, to]`). |
| `hr.sidebar_items.leave_applications` | `hr.SidebarItem` | Written (Register) | Sidebar link (`section: "leaves"`, `order: 50`, `icon: "calendar"`, `allow: AllowView`). |
| `hr.sidebar_items.leaves_approved` | `hr.SidebarItem` | Written (Register) | Sidebar link (`section: "leaves"`, `order: 51`, `icon: "check"`, `allow: AllowView`). |
| `hr.sidebar_items.leaves_rejected` | `hr.SidebarItem` | Written (Register) | Sidebar link (`section: "leaves"`, `order: 52`, `icon: "x"`, `allow: AllowView`). |
| `hr.employee_detail_links.leave_allocations` | `hr.EmployeeDetailLink` | Written (Register) | Employee detail sidebar link (`title: "Leave Allocation"`, `order: 20`) pointing to `/dashboard/hr/leaves/employees/{id}/allocations`. |
| `dashboard.apps.p_hr_leaves` | `dashboard.AppTile` | Written (Register) | Addon tile (`Key: "p_hr_leaves"`, `VerboseName: "Leaves"`, `Icon: "calendar"`, `Type: PluginTypeAddon`, `Route: "GET /dashboard/hr/leaves/applications"`). |
| `users.allowlists` | `*allowlists` (via `users.SetAllowlist`) | Mutated (Register) | Initializes `AllowView` (`"hr_leaves.view"`) and `AllowMutate` (`"hr_leaves.mutate"`) to empty slices (superuser-only until granted). |
| `migrations` | `*migration.Registry` | Mutated (Register) | Adds `hr_leaves` migrations v1 (`create_hr_leaves_configurable`), v2 (`drop_hr_leave_types_entity`), and v3 (`add_employee_leave_allocations`). |
| `routes` / `html_frags` | Registry maps | Mutated (Register) | Mounts 54 routes and registers 3 HTML fragments. |
| `db.pg` | `*pgxpool.Pool` | Read (request/service/startup time) | Shared PostgreSQL pool for queries, transactions, and the accrual startup hook. |
| `users.guards.auth` | `func(*core.App, http.Handler) http.Handler` | Read (route build) | Auth wrapper applied to every mounted route; falls back to pass-through if absent. |
| `users.current_user` | `func(context.Context) (int64, string, bool, bool)` | Read (request time) | Resolves the current actor via `hr.CurrentActor`. |
| `hr_holidays.services.resolve_range` | `hrholidays.ResolveRangeFunc` | Read (optional) | Resolves working days, weekends, and holidays; falls back to `hrholidays.ResolveRange` when `pool != nil`. |

## Surface Area

### HTTP Routes (`routeOwner = "hr_leaves"`)

`install` mounts **25 route specs** (**54 total routes**: 13 `GET` × 3 including `_partial`/`_nav`, 3 `QUERY` × 2 including `_partial`, and 9 `POST`):

| Route Name | Method | Path | Allowlist |
| --- | --- | --- | --- |
| `applications` / `applications_query` | `GET` / `QUERY` | `/dashboard/hr/leaves/applications` | `hr_leaves.view` |
| `approved` / `approved_query` | `GET` / `QUERY` | `/dashboard/hr/leaves/approved` | `hr_leaves.view` |
| `rejected` / `rejected_query` | `GET` / `QUERY` | `/dashboard/hr/leaves/rejected` | `hr_leaves.view` |
| `create` / `create_submit` | `GET` / `POST` | `/dashboard/hr/leaves/create` | `hr_leaves.view` |
| `eligible_types` | `GET` | `/dashboard/hr/leaves/eligible-types` | `hr_leaves.view` |
| `detail` | `GET` | `/dashboard/hr/leaves/{id}` | `hr_leaves.view` |
| `edit` / `edit_submit` | `GET` / `POST` | `/dashboard/hr/leaves/{id}/edit` | `hr_leaves.view` |
| `delete` / `delete_submit` | `GET` / `POST` | `/dashboard/hr/leaves/{id}/delete` | `hr_leaves.view` |
| `approve` / `approve_submit` | `GET` / `POST` | `/dashboard/hr/leaves/{id}/approve` | `hr_leaves.view` |
| `reject` / `reject_submit` | `GET` / `POST` | `/dashboard/hr/leaves/{id}/reject` | `hr_leaves.mutate` |
| `revoke_rejection` / `revoke_rejection_submit` | `GET` / `POST` | `/dashboard/hr/leaves/{id}/revoke-rejection` | `hr_leaves.mutate` |
| `revoke_approval` / `revoke_approval_submit` | `GET` / `POST` | `/dashboard/hr/leaves/{id}/revoke-approval` | `hr_leaves.mutate` |
| `employee_allocations` | `GET` | `/dashboard/hr/leaves/employees/{id}/allocations` | `hr_leaves.view` |
| `employee_allocations_submit` | `POST` | `/dashboard/hr/leaves/employees/{id}/allocations` | `hr_leaves.mutate` |
| `employee_allocations_run` | `POST` | `/dashboard/hr/leaves/employees/{id}/allocations/run` | `hr_leaves.mutate` |

### Migrations & Schema (`hr_leaves`)

| Version | Name | Summary |
| --- | --- | --- |
| 1 | `create_hr_leaves_configurable` | Creates schema `hr_leaves` and 4 tables (`hr_leave_applications`, `hr_leave_journal`, `hr_leave_accrual_runs`, `hr_leave_attendance_uses`) with indexes; idempotently migrates existing rows from legacy `hr.*` tables when target tables are empty and advances sequences. `Down` drops all 4 tables. |
| 2 | `drop_hr_leave_types_entity` | If `hr_leaves.hr_leave_types` exists, backfills `text` `leave_type` code columns on all 4 tables, rebuilds affected indexes, drops `leave_type_id`, and drops `hr_leaves.hr_leave_types`. `Down` is a no-op. |
| 3 | `add_employee_leave_allocations` | Creates `hr_leaves.hr_employee_leave_allocations` (nullable per-employee overrides for `enabled`, `accrual_amount`, `schedule_kind`, `schedule_month`, `schedule_day`, `consecutive_required`, `max_balance`) and `hr_leaves.hr_leave_employee_accrual_runs` (unique per `(user_id, leave_type, period_key)`). `Down` drops both tables. |

### Services, Types & Constants

- **Allowlists**: `AllowView` (`"hr_leaves.view"`), `AllowMutate` (`"hr_leaves.mutate"`).
- **Statuses**: `StatusPending` (`"pending"`), `StatusApproved` (`"approved"`), `StatusRejected` (`"rejected"`).
- **Day parts**: `DayPartFull` (`"full"`), `DayPartFirstHalf` (`"first_half"`), `DayPartSecondHalf` (`"second_half"`).
- **Accrual modes**: `AccrualNone`, `AccrualPeriodic`, `AccrualAttendanceStreak`, `AccrualCompOff`.
- **Hardcoded catalog**: `LeaveTypes` (`casual`, `sick`, `privilege`, `co`, `lwp`), `LeaveType`, `GetLeaveType`, `LeaveTypeName`, `AllocatableLeaveTypes`.
- **Balances & journal services**: `LeaveBalanceSummary`, `CreditJournalFunc`, `DeleteJournalEntryFunc`, `LeaveBalancesFunc`, `UnpaidLeaveDaysFunc`, `CreditJournalByCode`, `LoadLeaveBalances`, `ComputeUnpaidLeaveDays`.
- **Probation, calculation & accrual**: `IsPrivilegeLeaveEligible`, `EmployeeLeaveAllocation`, `EffectiveAccrualConfig`, `ResolveEffectiveAccrualConfig`, `LoadEmployeeLeaveAllocations`, `LoadAllEmployeeLeaveAllocations`, `SaveEmployeeLeaveAllocation`, `ComputeWorkingDays`, `EvaluateAccruals`.
- **Lifecycle**: `GetPlugin`, `RegisterPhaseMeta`, `RegisterPhase`, `Install`.

### HTML Fragments (`plugins/hr_leaves/lib/fragments`)

Registers 3 HTML fragments: `FragDocument` (`"lariv.hr_leaves.document"`), `FragNav` (`"lariv.hr_leaves.nav"`), and `FragBody` (`"lariv.hr_leaves.body"`).

Components & helpers: `Shell`, `Nav`, `Body`, `Fail`, `LeaveList`, `LeaveDetail`, `LeaveForm`, `RejectForm`, `ConfirmAction`, `WithPage`, `PageFrom`, and view structs (`Page`, `UserOption`, `TabLink`, `LeaveRow`, `LeaveListView`, `LeaveDetailView`, `LeaveTypeOption`, `LeaveFormView`).

## Examples

All snippets below have verified, runnable counterparts in [lib/example_test.go](./lib/example_test.go) (no Postgres required).

### 1. Inspecting plugin metadata

```go
p := hrleaves.GetPlugin()
fmt.Println("name:", p.Name)
fmt.Println("version:", p.Version)
fmt.Println("fingerprint:", p.Fingerprint)
fmt.Println("dependencies:", len(p.Dependencies))
fmt.Println("register:", p.Register[0].Name)
```

Output:

```text
name: lariv.hr_leaves
version: v0.0.1
fingerprint: 550b5ca1-4378-428d-be64-9d3ea47fa47b
dependencies: 8
register: lariv.hr_leaves.register
```

### 2. Installing routes, fragments, services, allowlists, and dashboard tile

```go
app := &core.App{}
app.SetItem(&map[string]core.AppGetter[httplib.Route]{}, "routes")
app.SetItem(&map[string]httplib.HTMLFrag{}, "html_frags")
app.SetItem(&migration.Registry{}, "migrations")
app.SetItem(&map[string]any{}, "dashboard", "apps")
app.SetItem(func(_ *core.App, next http.Handler) http.Handler { return next }, "users", "guards", "auth")
_ = userslib.InstallRoleCatalog(app)

err := hrleaves.Install(app)
routes, _ := app.GetItem[*map[string]core.AppGetter[httplib.Route]]("routes")
frags, _ := app.GetItem[*map[string]httplib.HTMLFrag]("html_frags")
tile, _ := app.GetItem[dashboard.AppTile]("dashboard", "apps", "p_hr_leaves")
_, hasCredit := app.GetItem[hrleaves.CreditJournalFunc]("hr_leaves", "services", "credit_journal")
_, hasDelete := app.GetItem[hrleaves.DeleteJournalEntryFunc]("hr_leaves", "services", "delete_journal_entry")
_, hasBalances := app.GetItem[hrleaves.LeaveBalancesFunc]("hr_leaves", "services", "leave_balances")

fmt.Println("err:", err)
fmt.Println("routes:", len(*routes))
fmt.Println("fragments:", len(*frags))
fmt.Println("tile:", tile.Key, tile.VerboseName, tile.Icon, tile.Route)
fmt.Println("services:", hasCredit, hasDelete, hasBalances)
fmt.Println("view admin/superuser:",
	userslib.Allowed(app, hrleaves.AllowView, userslib.RoleAdmin),
	userslib.Allowed(app, hrleaves.AllowView, userslib.RoleSuperuser))
fmt.Println("mutate admin/superuser:",
	userslib.Allowed(app, hrleaves.AllowMutate, userslib.RoleAdmin),
	userslib.Allowed(app, hrleaves.AllowMutate, userslib.RoleSuperuser))
```

Output:

```text
err: <nil>
routes: 46
fragments: 3
tile: p_hr_leaves Leaves calendar GET /dashboard/hr/leaves/applications
services: true true true
view admin/superuser: false true
mutate admin/superuser: false true
```

### 3. Looking up hardcoded leave types

```go
for _, code := range []string{"casual", "sick", "privilege", "co", "unknown"} {
	lt, ok := hrleaves.GetLeaveType(code)
	fmt.Printf("%s: ok=%t name=%s mode=%s\n", code, ok, hrleaves.LeaveTypeName(code), lt.AccrualMode)
}
```

Output:

```text
casual: ok=true name=Casual mode=periodic
sick: ok=true name=Sick mode=periodic
privilege: ok=true name=Privilege mode=attendance_streak
co: ok=true name=Comp-Off (CO) mode=comp_off
unknown: ok=false name=unknown mode=
```

### 4. Computing working days with sandwich and half-day rules

```go
app := &core.App{}
app.SetItem(hrholidays.ResolveRangeFunc(func(_ context.Context, _ int64, from, to time.Time) ([]hrholidays.ResolvedDay, error) {
	var out []hrholidays.ResolvedDay
	for cur := from; !cur.After(to); cur = cur.AddDate(0, 0, 1) {
		isWorking := cur.Weekday() != time.Sunday && cur.Day() != 8
		out = append(out, hrholidays.ResolvedDay{
			Date:         cur,
			DateKey:      cur.Format("2006-01-02"),
			IsWorkingDay: isWorking,
		})
	}
	return out, nil
}), "hr_holidays", "services", "resolve_range")

sd := time.Date(2026, 12, 6, 0, 0, 0, 0, time.UTC)
ed := time.Date(2026, 12, 9, 0, 0, 0, 0, time.UTC)

workDays, _ := hrleaves.ComputeWorkingDays(context.Background(), app, nil, 1, sd, ed, hrleaves.DayPartFull, false)
sandwichDays, _ := hrleaves.ComputeWorkingDays(context.Background(), app, nil, 1, sd, ed, hrleaves.DayPartFull, true)
halfDay, _ := hrleaves.ComputeWorkingDays(context.Background(), app, nil, 1, ed, ed, hrleaves.DayPartFirstHalf, false)

fmt.Println("working:", workDays)
fmt.Println("sandwich:", sandwichDays)
fmt.Println("half_day:", halfDay)
```

Output:

```text
working: 2
sandwich: 4
half_day: 0.5
```

## Key Design Decisions

- **Hardcoded leave type catalog**: Migration v2 collapsed `hr_leaves.hr_leave_types` into `text` `leave_type` codes across all four tables. Paid built-in entries (`casual`, `sick`, `privilege`, `co`) have `AllowNegativeBalance: false`; `lwp` is unpaid (`IsPaid: false`, `AllowNegativeBalance: true`, `AccrualMode: AccrualNone`). All five support half-day requests. Leave-type dropdowns are refreshed dynamically by `<lariv-leave-type-sync>` via `GET /dashboard/hr/leaves/eligible-types`, hiding disabled overrides, privilege leave during probation, and types whose balance cannot cover the requested working days. Only superadmins see or can submit `applied_by_id`.
- **Monthly-scaled periodic accrual & first-year joining date**: `Install` registers a `ServeStartup` goroutine that invokes `EvaluateAccruals` immediately and then sleeps until the next UTC hour (`hr.DurationUntilNextHour`). Both periodic and attendance-streak evaluators compute civil dates in `eff.Timezone` (default `Asia/Kolkata`), and `EvaluateAccruals` skips any leave type whose effective `AccrualAmount <= 0`. Periodic accruals configured as `yearly` are scaled down to a monthly rate (`AccrualAmount / 12`, rounded to `0.01`) instead of credited as an unconditional annual lump sum. Each run backfills elapsed due `monthly:YYYY-MM` periods in the current accrual year up to today, skips periods already recorded (including legacy `yearly:YYYY` runs for that accrual year), and respects `hr.hr_employees.date_of_joining` (future joiners accrue nothing, and the joining month only counts when the employee joined on the 1st).
- **Working-day resolution fallback chain**: `ComputeWorkingDays` checks `hr_holidays.services.resolve_range` on the bus first, falls back to `hrholidays.ResolveRange(ctx, pool, ...)` when `pool != nil`, and falls back to inclusive calendar-day counting if neither returns days. Half-day requests spanning multiple dates are rejected.
- **Transactional state transitions**: `approveLeave` and `rejectLeave` lock the application row with `FOR UPDATE` and require `status == "pending"`. `approveLeave` checks balances with a `-1e-9` tolerance only when `!lt.AllowNegativeBalance`, and writes a `-workingDays` debit linked by `application_id`. `revokeLeaveDecision` deletes journal rows matching `application_id` and resets the application to `pending`.
- **Authorization boundary nuances**: List handlers filter non-superusers to `applied_by_id = actorID`; `detail` allows applicant, direct manager (`hr.hr_employees.manager_id`), or superuser; `edit*`/`delete*` allow applicant or superuser (`editSubmit` requires `pending`, while `deleteSubmit` does not check `status`). `approve` / `approve_submit` are mounted under `AllowView` rather than `AllowMutate`, and `approve`, `reject`, `revokeRejection`, and `revokeApprovalSubmit` do not re-check `actorMayApprove` server-side—only `detail` hides the action buttons when `!canApprove`.
- **Fail-closed allowlists & auth fallback**: Both `AllowView` and `AllowMutate` are seeded empty at install time (superuser-only until granted). If `users.guards.auth` is absent when a route factory runs, it degrades to a pass-through wrapper while the inner handler still requires `hr.CurrentActor`.
- **Status-preserving 422 rendering & `QUERY` body priority**: `renderPage` enables `page.Modal` only on `GET` partial requests so validation errors re-render inline inside `<lariv-form>` without nesting a second modal. `requestValues` merges URL query parameters with a bounded (`1 MiB`) `QUERY` body, giving body parameters precedence.
- **Pending-only list context menu**: `LeaveList` emits Edit/Delete context-menu items only for rows whose status is `"Pending"`.
