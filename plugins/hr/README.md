# `lariv.hr`

`lariv.hr` (`v0.0.1`, fingerprint `d8021f80-2c78-4979-b5a1-716ab84d74f1`) is the core plugin of the Lariv HR Suite. It manages employee, ex-employee, and applicant domain models, the People hub, the dashboard profile-completion gate, HR and leave-calculation preferences, employee-code templating, attendance geofence punching, leave approval and automated streak-based allocation, PostgreSQL schema migrations (`v1`–`v7`), guarded HTTP routes, HTML fragments (plus patching `lariv.users.user_detail` for self-service employee details), and the bus services and extension hooks consumed by sibling HR plugins.

## Lifecycle & Dependencies

```mermaid
flowchart LR
    subgraph External["External Plugin Phases"]
        PG["lariv.pgdb<br/>(provide, register_config)"]
        MG["lariv.migration<br/>(provide)"]
        HS["lariv.http_server<br/>(provide_routes, provide_html_frags)"]
        WC["lariv.web_components<br/>(provide, register_route)"]
        US["lariv.users<br/>(register)"]
        DB["lariv.dashboard<br/>(provide_apps, register)"]
        FS["lariv.filesystem<br/>(provide, register)"]
        CM["lariv.codemirror<br/>(provide, register)"]
        OTP["lariv.otp<br/>(provide, register)"]
    end

    subgraph P["Provide"]
        HRP["lariv.hr.provide<br/>(SeedExtensions: 5 bus maps)"]
    end

    subgraph R["Register"]
        HRR["lariv.hr.register<br/>(Install)"]
        IM["installModels (7 pgdb.Models)"]
        IMI["installMigration (v1..v7)"]
        IS["installServices (21 bus funcs)"]
        IF["installFragments (3 html_frags + user_detail patch)"]
        IRT["installRoutes (44 routes incl. 2 dashboard overrides)"]
        IA["installAllowlists (5 empty allowlists)"]
        IE["installBaseExtensions (2 sidebar items + detail link)"]
        IT["dashboard.apps.p_hr"]
    end

    HRP --> HRR
    PG --> HRR
    MG --> HRR
    HS --> HRR
    WC --> HRR
    US --> HRR
    DB --> HRR
    FS --> HRR
    CM --> HRR
    OTP --> HRR
    HRR --> IM --> IMI --> IS --> IF --> IRT --> IA --> IE --> IT
```

Phase metadata exported from `plugins/hr/lib`:

| Phase Meta | Phase Name | Stage | Fingerprint |
| --- | --- | --- | --- |
| `ProvidePhaseMeta` | `lariv.hr.provide` | Provide | `0553a2cc-f070-45f1-a79b-84965c727da5` |
| `RegisterPhaseMeta` | `lariv.hr.register` | Register | `3d5db0d1-f475-4138-a548-3937821e7d5d` |

`ProvidePhase.Begin` calls `SeedExtensions`; `ProvidePhase.End` deletes the top-level `"hr"` key from `core.App`. `RegisterPhase.Begin` calls `Install`; `RegisterPhase.End` is a no-op.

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
| `lariv.filesystem` | `v0.0.1` | `9d9d86f2-a618-42a3-a86a-f21c0d409fcb` |
| `lariv.codemirror` | `v0.0.1` | `d6047760-0819-4294-b095-78bca2edfd61` |
| `lariv.otp` | `v0.0.1` | `0cf7c4a1-ecb8-4393-87b0-7d87c39ba655` |

`RegisterPhaseMeta` declares 17 phase dependencies: `ProvidePhaseMeta`, `pgdblib.ProvidePgDBPhaseMeta`, `pgdblib.RegisterPgDBConfigPhaseMeta`, `migrationlib.ProvideMigrationPhaseMeta`, `httpserverlib.ProvideRoutesPhaseMeta`, `httpserverlib.ProvideHTMLFragsPhaseMeta`, `webcomponentslib.ProvideWebComponentsPhaseMeta`, `webcomponentslib.RegisterWebComponentsRoutePhaseMeta`, `userslib.RegisterPhaseMeta`, `dashboardlib.ProvideAppsPhaseMeta`, `dashboardlib.RegisterPhaseMeta`, `filesystemlib.ProvideFilesystemPhaseMeta`, `filesystemlib.RegisterPhaseMeta`, `larivcodemirrorlib.ProvideCodemirrorPhaseMeta`, `larivcodemirrorlib.RegisterCodemirrorPhaseMeta`, `otplib.ProvideOTPPhaseMeta`, and `otplib.RegisterPhaseMeta`.

## Bus Keys

| Key Path | Go Type | Access | Purpose |
| --- | --- | --- | --- |
| `db.pg` | `*pgxpool.Pool` | Read (request/service time) | Shared PostgreSQL pool for all HR queries and transactions. |
| `users.guards.auth` | `func(*core.App, http.Handler) http.Handler` | Read (Register / route build) | Wraps every mounted route for session authentication. |
| `users.current_user` | `CurrentUserFunc` | Read (request time) | Resolves the effective `users.Actor` for scope, self-service, and allowlist checks. |
| `users.allowlists` | `*allowlists` (via `users.SetAllowlist` / `users.Allowed`) | Mutated (Register), Read | Initializes `AllowHrHome`, `AllowHrPeopleView`, `AllowEmployeeMutate`, `AllowExEmployeeMutate`, and `AllowHrPrefsAdmin` empty (superuser-only until granted). |
| `users.services.set_password` | `func(context.Context, int64, string) (users.User, error)` | Read (optional) | Sets password when `createHrUser` is given a non-empty plain password. |
| `filesystem.services.create_file_at` | `fsLib.CreateFileAtFunc` | Read (uploads) | Stores employee/applicant uploads under `["hr", "employees", "<id>"]` or `["hr", "applicants", "<userID>"]`. |
| `filesystem.services.replace_content` | `fsLib.ReplaceContentFunc` | Read (uploads) | Overwrites an existing upload VNode in place before falling back to `create_file_at`. |
| `otp.services.send_email` | `SendEmailFunc` | Read (optional) | Best-effort delivery of portal credentials (`sendPortalCredentialsEmail`). |
| `models.hr.{employee,applicant,ex_employee,holiday,attendance,leave_application,overtime_application}` | `*pgdb.Model` | Written (Register), Read | Column catalogs (7 models). `employee` carries full field definitions joined with `users.users`; the other 6 are registered with schema, table, and default search field. |
| `hr.sidebar_items` | `*map[string]any` of `SidebarItem` | Seeded (Provide), Mutated (Register) | Shared HR sidebar entries (seeded with `people` at order `10` and `preferences` at order `1000`). |
| `hr.employee_detail_links` | `*map[string]any` of `EmployeeDetailLink` | Seeded (Provide), Mutated (Register) | Employee-record sidebar tabs (seeded with `detail` at order `0`). |
| `hr.employee_detail_actions` | `*map[string]any` of `EmployeeDetailAction` | Seeded (Provide), Read | Extra action buttons rendered in the employee detail header. |
| `hr.employee_bulk_actions` | `*map[string]any` of `EmployeeBulkAction` | Seeded (Provide), Read | Extra `<lariv-selection-action>` items rendered in the Employees table bulk menu. |
| `hr.preferences_addons` | `*map[string]any` of `PreferencesAddon` | Seeded (Provide), Read | Extra sections rendered and saved on `/dashboard/hr/preferences`. |
| `hr.services.get_employee` | `GetEmployeeFunc` | Written (Register) | Loads an employee joined with `users.users` by employee ID. |
| `hr.services.get_ex_employee` | `GetExEmployeeFunc` | Written (Register) | Loads an ex-employee snapshot by ID. |
| `hr.services.get_applicant` | `GetApplicantFunc` | Written (Register) | Loads an applicant row by ID. |
| `hr.services.employee_for_user` | `EmployeeForUserFunc` | Written (Register) | Loads the first employee record linked to a `user_id`. |
| `hr.services.delete_employee` | `DeleteEmployeeFunc` | Written (Register) | Deletes an `hr_employees` row by ID. |
| `hr.services.terminate_employee` | `TerminateEmployeeFunc` | Written (Register) | Copies an employee snapshot to `hr_ex_employees` and deletes `hr_employees` atomically. |
| `hr.services.get_preferences` | `GetPreferencesFunc` | Written (Register) | Loads singleton `hr_preferences` (`id = 1`), creating it if absent. |
| `hr.services.save_preferences` | `SavePreferencesFunc` | Written (Register) | Validates and updates singleton `hr_preferences`. |
| `hr.services.load_employee_id_format` | `LoadEmployeeIDFormatFunc` | Written (Register) | Returns configured `employee_id_format`, or `DefaultEmployeeIDFormat`. |
| `hr.services.render_employee_code` | `RenderEmployeeCodeFunc` | Written (Register) | Renders an employee code from a Go `text/template` string. |
| `hr.services.employee_profile_complete` | `EmployeeProfileCompleteFunc` | Written (Register) | Reports whether `EmployeeProfileGaps` is empty. |
| `hr.services.leave_journal_balances` | `LeaveJournalBalancesFunc` | Written (Register) | Sums `hr_leave_journal.amount` grouped by `leave_type`. |
| `hr.services.evaluate_due_leaves` | `EvaluateDueLeavesFunc` | Written (Register) | Evaluates automated casual/sick/privilege leave grants. |
| `hr.services.managed_applicant_ids` | `ManagedApplicantIDsFunc` | Written (Register) | Lists `user_id` values whose `employee.manager_id` matches the manager. |
| `hr.services.user_is_leave_manager` | `UserIsLeaveManagerFunc` | Written (Register) | Reports whether any employee references `userID` as `manager_id`. |
| `hr.services.approve_leave` | `func(context.Context, int64, int64) error` | Written (Register) | Approves a pending leave and debits `JournalOnApprove` (`-1`) in one tx. |
| `hr.services.revoke_approval` | `func(context.Context, int64) error` | Written (Register) | Deletes approval and credits `JournalOnRelease` (`+1`) in one tx. |
| `hr.services.reject_leave` | `func(context.Context, int64, int64, *string) error` | Written (Register) | Rejects a pending leave application. |
| `hr.services.revoke_rejection` | `func(context.Context, int64) error` | Written (Register) | Deletes a rejection record. |
| `hr.services.punch_in` | `PunchInFunc` | Written (Register) | Creates an open attendance row after tenure, open-row, and geofence checks. |
| `hr.services.punch_out` | `PunchOutFunc` | Written (Register) | Closes the latest open attendance row after geofence checks. |
| `dashboard.apps.p_hr` | `dashboard.AppTile` | Written (Register) | Launchpad tile (`Key: "p_hr"`, `VerboseName: "HR"`, `Icon: "users-group"`, `Route: "GET /dashboard/hr"`, `Type: PluginTypeApp`). |
| `migrations` | `*migration.Registry` | Mutated (Register) | Registers `hr` migrations `v1`–`v7`. |
| `routes` / `html_frags` | Registry maps | Mutated (Register) | Mounts 44 routes (including 2 replaced `/dashboard` routes), registers 3 HR fragments, and wraps `lariv.users.user_detail`. |

## Surface Area

### Configuration & Allowlists

There is no TOML config section. Runtime settings live in `hr.hr_preferences` (singleton `id = 1`) and `hr.hr_leave_calc_preferences` (one row per `casual`, `sick`, `privilege`).

Allowlist constants installed empty (superuser-only until granted):

- `AllowHrHome` (`"hr.home"`)
- `AllowHrPeopleView` (`"hr.people_view"`)
- `AllowEmployeeMutate` (`"hr.employee_mutate"`)
- `AllowExEmployeeMutate` (`"hr.ex_employee_mutate"`)
- `AllowHrPrefsAdmin` (`"hr.prefs_admin"`)

### HTTP Routes (`routeOwner = "hr"`)

`installRoutes` mounts **19 route specs** plus **2 replaced dashboard routes** (**44 total handlers**: 11 `GET` × 3 including `_partial`/`_nav`, 1 `QUERY` × 2 including `_partial`, 7 `POST`, and 2 `httplib.Replace` dashboard handlers):

| Route Name | Method | Path | Guard |
| --- | --- | --- | --- |
| `hr_home` | `GET` | `/dashboard/hr` | `AllowHrHome` |
| `people` / `people_query` | `GET` / `QUERY` | `/dashboard/hr/people` | `AllowHrPeopleView` |
| `employee_create` / `employee_create_submit` | `GET` / `POST` | `/dashboard/hr/employees/create` | `AllowEmployeeMutate` |
| `employee_detail` | `GET` | `/dashboard/hr/employees/{id}` | `AllowHrPeopleView` |
| `employee_edit` / `employee_edit_submit` | `GET` / `POST` | `/dashboard/hr/employees/{id}/edit` | `AllowEmployeeMutate` |
| `employee_delete` / `employee_delete_submit` | `GET` / `POST` | `/dashboard/hr/employees/{id}/delete` | `AllowEmployeeMutate` |
| `employee_terminate` / `employee_terminate_submit` | `GET` / `POST` | `/dashboard/hr/employees/{id}/terminate` | `AllowEmployeeMutate` |
| `ex_employee_create` / `ex_employee_create_submit` | `GET` / `POST` | `/dashboard/hr/ex-employees/create` | `AllowExEmployeeMutate` |
| `ex_employee_detail` | `GET` | `/dashboard/hr/ex-employees/{id}` | `AllowHrPeopleView` |
| `preferences` / `preferences_submit` | `GET` / `POST` | `/dashboard/hr/preferences` | `AllowHrPrefsAdmin` |
| `self_employee_edit` / `self_employee_edit_submit` | `GET` / `POST` | `/dashboard/hr/profile/edit` | `authenticated` (any signed-in user) |
| `dashboard` / `dashboard_submit` | `GET` / `POST` | `/dashboard` *(replaced)* | `authenticated` (profile-completion gate) |

### Models & Migrations

Schema migrations registered under `"hr"`:

| Version | Name | Summary |
| --- | --- | --- |
| 1 | `create_hr` | Enables `pg_trgm` and `postgis` in `public`; creates enum `hr.hr_blood_group` and 17 tables (`hr_job_forms`, `hr_applicants`, `hr_employees`, `hr_ex_employees`, `hr_holidays`, `hr_attendances`, `hr_leave_applications`, `hr_approved_leaves`, `hr_rejected_leaves`, `hr_leave_journal`, `hr_leave_calc_preferences`, `hr_leave_attendance_uses`, `hr_leave_evaluation_runs`, `hr_overtime_applications`, `hr_approved_overtimes`, `hr_rejected_overtimes`, `hr_preferences`). |
| 2 | `add_employee_resume_vnode_id` | Adds `resume_vnode_id` FK to `filesystem.filesystem_nodes(id)` (`ON DELETE SET NULL`) and index on `hr_employees`. |
| 3 | `add_shift_duration_to_hr_preferences` | Adds nullable `shift_duration bigint` (nanoseconds) to `hr_preferences`. |
| 4 | `add_working_hours_to_hr_employees` | Adds nullable `working_hours bigint` to `hr_employees`. |
| 5 | `add_schedule_and_timezone_to_hr` | Adds `schedule_id bigint` to `hr_employees`, and `default_timezone text NOT NULL DEFAULT 'Asia/Kolkata'` + `default_schedule_id bigint` to `hr_preferences`. |
| 6 | `drop_employee_work_times` | Drops `work_start`, `work_end`, and `working_hours` from `hr_employees`. |
| 7 | `drop_employee_user_copy_columns` | Drops duplicated `name`, `mobile`, and `email` columns from `hr_employees` (now read via join with `users.users`). |

Cross-plugin tables queried directly: `users.users` (employee join, display labels, user creation), `filesystem.filesystem_nodes` (FK target), and `hr_holidays.hr_work_schedules` (schedule names/options in People hub and employee forms).

Exported domain structs in `lib/model.go`: `Applicant`, `JobForm`, `Employee` (`DisplayName`), `ExEmployee`, `Holiday`, `Attendance`, `LeaveApplication`, `ApprovedLeave`, `RejectedLeave`, `LeaveJournalEntry`, `OvertimeApplication`, `ApprovedOvertime`, `RejectedOvertime`, `Preferences` (`AttendanceZone`), `LeaveCalcPreference`, `LeaveAttendanceUse`, `LeaveEvaluationRun`.

Constants and choice slices: `LeaveCasual`, `LeaveSick`, `LeavePrivilege`, `LeaveCO`, `ScheduleMonthly`, `ScheduleYearly`, `DayLast`, `JournalOnApprove` (`-1`), `JournalOnRelease` (`1`), `GenderMale`, `GenderFemale`, `GenderOther`, `GenderPreferNotToSay`, `BloodGroupValues`, `MaritalStatuses`, `AccountTypes`, `DisabilityTypes`, `MinAttendanceRangeMeters` (`1.0`), `MaxAttendanceRangeMeters` (`100000.0`), `MinEmploymentBeforeAttendance` (`24h`), `DefaultEmployeeIDFormat`, `DefaultLeaveTimezone` (`"Asia/Kolkata"`), `RoleUnassigned`, `RoleSuperuser`.

### Extension Hooks, Search & Helper APIs

- **Extension registry helpers**: `SeedExtensions`, `RegisterSidebarItem` / `SidebarItems`, `RegisterEmployeeDetailLink` / `EmployeeDetailLinks`, `RegisterEmployeeDetailAction` / `EmployeeDetailActions`, `RegisterEmployeeBulkAction` / `EmployeeBulkActions`, `RegisterPreferencesAddon` / `PreferencesAddons`.
- **Sidebar & scoping**: `Menu`, `RecordMenu` (`RecordLink`), `EmployeeMenu`, `SelfService`, `ManagerQueueVisible`, `CurrentActor`, `IsSuperuser`, `Allowed`, `SetAllowlist`.
- **Employee codes & profiles**: `RenderEmployeeCode`, `EmployeeIDFormatHint`, `EmployeeProfileGaps`, `EmployeeProfileComplete`.
- **Leave calculation** (`lib/leave_calc.go`): `CivilDate` (`NewCivilDate`, `TimeUTC`, `AddDays`, `Weekday`, `Before`, `After`, `String`), `ScheduleKind` (`ScheduleKindMonthly`, `ScheduleKindYearly`, `ParseScheduleKind`), `DaySpec` (`ParseDaySpec`), `ParseMonth`, `LeaveSchedule`, `ValidateSchedule`, `ScheduleFromRow`, `LeaveTypeCalc` (`IsActive`), `LeaveCalcPreferencesInput`, `ParseLeaveCalcPreferencesInput`, `LoadLeaveCalcPreferences`, `SaveLeaveCalcPreferences`, `TimezoneIsValid`, `DuePeriod`, `RangeStart`, `CollectStreaks`, `PrivilegeGrantChunks`, `DurationUntilNextHour`, `EvaluateDueLeaves`, `EvaluateDueLeavesAt`.
- **Shared list search** (`lib/search.go`): `ListSearch` (`NewListSearch`, `Condition`), `HolidaySearchModel`, `AttendanceSearchModel`, `LeaveSearchModel`, `OvertimeSearchModel`, `ApprovedOvertimeSearchModel`.
- **Errors & bus helper**: `Pool`, `ErrValidation`, `ErrNotFound`, `ErrForbidden`, `ValidationError`, `NotFoundError`, `ForbiddenError`, `MissingHrProfile` (`MissingApplicant`, `MissingEmployee`, `MissingExEmployee`).

### HTML Fragments (`plugins/hr/lib/fragments`)

- **Registered HTML fragments**:
  - `FragDocument` (`"lariv.hr.document"`) — `Shell`
  - `FragNav` (`"lariv.hr.nav"`) — `Nav`
  - `FragBody` (`"lariv.hr.body"`) — `Body` (wraps `Main` in `<lariv-modal>` only on `GET` partial requests)
- **Fragment patch**: `patchUserProfileFragment` wraps `lariv.users.user_detail` so `/users/self` (and its `/partials`/`/nav` variants) appends the signed-in user's read-only employee details and an edit modal link to `/dashboard/hr/profile/edit`.
- **Components & helpers**: `Shell`, `Nav`, `Body`, `Breadcrumbs`, `Sidebar`, `PeopleHub`, `Detail`, `PersonCreate`, `ApplicantForm`, `EmployeeForm`, `DeleteConfirm`, `Terminate`, `DataTable`, `PreferencesForm`, `TitleCase`, `Child`, `Fail`, `WithPage`, `PageFrom`, and view structs (`Crumb`, `SidebarItemView`, `SidebarSection`, `Page`, `PeopleRow`, `PeopleHubView`, `Field`, `DetailView`, `PersonFormView`, `ApplicantValues`, `ApplicantFormView`, `ScheduleOption`, `EmployeeValues`, `EmployeeFormView`, `ConfirmDelete`, `TerminateForm`, `BulkActionItem`, `SortHeader`, `DataTableView`, `PreferencesView`).

## Examples

All snippets below have verified, runnable counterparts in [lib/example_test.go](./lib/example_test.go) (no Postgres required).

### 1. Inspecting plugin metadata

```go
p := hr.GetPlugin()
fmt.Println("name:", p.Name)
fmt.Println("version:", p.Version)
fmt.Println("fingerprint:", p.Fingerprint)
fmt.Println("dependencies:", len(p.Dependencies))
fmt.Println("provide:", p.Provide[0].Name)
fmt.Println("register:", p.Register[0].Name)
```

Output:

```text
name: lariv.hr
version: v0.0.1
fingerprint: d8021f80-2c78-4979-b5a1-716ab84d74f1
dependencies: 10
provide: lariv.hr.provide
register: lariv.hr.register
```

### 2. Seeding extension maps in the Provide phase

```go
app := &core.App{}
_ = (hr.ProvidePhase{}).Begin(app)

for _, key := range []string{
	hr.SidebarItemsKey,
	hr.EmployeeDetailLinksKey,
	hr.EmployeeDetailActionsKey,
	hr.EmployeeBulkActionsKey,
	hr.PreferencesAddonsKey,
} {
	_, ok := app.GetItem[*map[string]any](hr.Namespace, key)
	fmt.Printf("%s: %t\n", key, ok)
}
```

Output:

```text
sidebar_items: true
employee_detail_links: true
employee_detail_actions: true
employee_bulk_actions: true
preferences_addons: true
```

### 3. Installing models, migrations, services, fragments, routes, and allowlists

```go
app := &core.App{}
app.SetItem(&map[string]core.AppGetter[httplib.Route]{}, "routes")
app.SetItem(&map[string]httplib.HTMLFrag{}, "html_frags")
app.SetItem(&migration.Registry{}, "migrations")
app.SetItem(&map[string]any{}, "dashboard", "apps")
app.SetItem(func(_ *core.App, next http.Handler) http.Handler { return next }, "users", "guards", "auth")
_ = userslib.InstallRoleCatalog(app)
_ = (hr.ProvidePhase{}).Begin(app)

err := hr.Install(app)
routes, _ := app.GetItem[*map[string]core.AppGetter[httplib.Route]]("routes")
frags, _ := app.GetItem[*map[string]httplib.HTMLFrag]("html_frags")
empModel, hasEmp := app.GetItem[*pgdb.Model]("models", hr.Namespace, "employee")
tile, _ := app.GetItem[dashboard.AppTile]("dashboard", "apps", hr.AppTileKey)
_, hasGetEmp := app.GetItem[hr.GetEmployeeFunc](hr.Namespace, "services", "get_employee")
_, hasPunchIn := app.GetItem[hr.PunchInFunc](hr.Namespace, "services", "punch_in")

fmt.Println("err:", err)
fmt.Println("routes:", len(*routes))
fmt.Println("fragments:", len(*frags))
fmt.Println("employee model:", hasEmp, empModel.Table)
fmt.Println("tile:", tile.Key, tile.VerboseName, tile.Icon, tile.Route)
fmt.Println("services:", hasGetEmp, hasPunchIn)
fmt.Println("allow home admin/superuser:",
	hr.Allowed(app, hr.AllowHrHome, userslib.RoleAdmin),
	hr.Allowed(app, hr.AllowHrHome, userslib.RoleSuperuser))
```

Output:

```text
err: <nil>
routes: 44
fragments: 3
employee model: true hr_employees
tile: p_hr HR users-group GET /dashboard/hr
services: true true
allow home admin/superuser: false true
```

### 4. Rendering default and custom employee codes

```go
joined := time.Date(2026, time.March, 1, 0, 0, 0, 0, time.UTC)
emp := hr.Employee{ID: 7, UserID: 42, DateOfJoining: &joined}
user := hr.UserSnapshot{ID: 42, Name: "Asha Rao", Role: hr.RoleUnassigned}

defCode, _ := hr.RenderEmployeeCode("", emp, user)
customCode, _ := hr.RenderEmployeeCode("EMP-{{ .employee.joined }}-{{ printf \"%04d\" .user.id }}", emp, user)

fmt.Println("default:", defCode)
fmt.Println("custom:", customCode)
```

Output:

```text
default: 202600042
custom: EMP-2026-0042
```

### 5. Collecting leave streaks and privilege-grant chunks

```go
mon, _ := hr.NewCivilDate(2026, time.June, 1) // Monday
tue, _ := hr.NewCivilDate(2026, time.June, 2)
wed, _ := hr.NewCivilDate(2026, time.June, 3)
thu, _ := hr.NewCivilDate(2026, time.June, 4)
fri, _ := hr.NewCivilDate(2026, time.June, 5)
nextMon, _ := hr.NewCivilDate(2026, time.June, 8)
tueNext, _ := hr.NewCivilDate(2026, time.June, 9)

closed := map[hr.CivilDate]struct{}{
	mon: {}, tue: {}, thu: {}, fri: {}, nextMon: {},
}
holidays := map[hr.CivilDate]struct{}{wed: {}} // skipped without breaking streak

streaks := hr.CollectStreaks(mon, tueNext, closed, holidays, nil, 4)
chunks := hr.PrivilegeGrantChunks(streaks[0], 2)

fmt.Println("streaks:", len(streaks), "len:", len(streaks[0]))
fmt.Println("chunks:", len(chunks), "first:", chunks[0][0], chunks[0][1])
```

Output:

```text
streaks: 1 len: 5
chunks: 2 first: 2026-06-01 2026-06-02
```

## Key Design Decisions

- **No duplicated user identity columns**: Migration `v7` dropped `name`, `mobile`, and `email` from `hr_employees`; `employeeColumns` and `employeeModel` read them live from `users.users` via `LEFT JOIN`. `ex_employees` intentionally stores a frozen snapshot captured on termination.
- **Dashboard profile gate with privilege stripping**: `installRoutes` replaces `GET`/`POST /dashboard` so non-superusers without a complete or verified employee profile are routed to the HR profile form, and complete-but-unverified profiles are held on a submitted message. Self-service submissions (`handleEmployeeGatePost`, `employeeSelfEditSubmit`) explicitly clear admin-only fields (`verified`, `manager_id`, `employee_code`, `date_of_joining`, `probation_end_date`, `schedule_id`, `base_salary`, `hourly_wage`) and only execute `applyProfile`.
- **No-secret `UserSnapshot` and template safety**: `userTemplateCtx` never exposes password hashes or salts. `RenderEmployeeCode` rejects Jinja syntax (`financecommon.RejectJinjaStatements`), uses `missingkey=error`, and rejects empty output or control characters.
- **Fail-closed allowlists and own-row scoping**: All 5 allowlists are seeded empty (superuser-only). `peopleScope` and `findEmployeeScoped` restrict non-superusers to their own `user_id` rows; `actorMayApprove` restricts approvals to superusers or the target employee's `manager_id`.
- **Two-phase extension registration & dropdown grouping**: `ProvidePhase` seeds all 5 extension maps before sibling HR plugins run `Register`. `hrSections` groups sidebar items with sections `holidays` (`Calendar`), `leaves` (`Leaves`), `overtime` (`Overtime`), and `off_days` (`Off Days`) into `<lariv-sidebar-menu-dropdown>` groups and auto-opens the group containing the active key.
- **Geofenced attendance with 24-hour tenure gate**: `punchIn` enforces employee existence, `MinEmploymentBeforeAttendance` (`24h` since `hr_employees.created_at`), no concurrent open punch, and Haversine geofence distance (`1 m`–`100 km`) when `hr_preferences` configures both latitude and longitude.
- **Pure, idempotent streak-based leave calculation**: `CivilDate`, `DuePeriod`, `RangeStart`, `CollectStreaks`, and `PrivilegeGrantChunks` are pure calendar functions. Weekends and holidays are skipped without breaking streaks; missing punches and approved leaves break streaks; `hr_leave_attendance_uses` prevents double-counting days, and `hr_leave_evaluation_runs` makes scheduled monthly/yearly runs idempotent (skipping impossible dates like day 31 in shorter months without backfilling missed periods).
- **Dashboard tile key convention**: Unlike plugins keyed by full name (`lariv.*`), `lariv.hr` registers its launchpad tile under `AppTileKey = "p_hr"`.
- **Self-profile fragment wrapping**: `patchUserProfileFragment` wraps `lariv.users.user_detail` in place so `/users/self` shows employee details without requiring `lariv.users` to depend on `lariv.hr`.
- **Best-effort credential email & 25 MB upload cap**: `sendPortalCredentialsEmail` swallows delivery errors so account creation never rolls back, and `saveEmployeeFile` caps uploads at `25 MiB` per slot, preferring `replace_content` before `create_file_at`.
