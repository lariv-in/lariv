# `lariv.hr_script_env`

`lariv.hr_script_env` (v0.0.1, fingerprint `c4a91e5b-3b2e-4f8a-9c71-6d4e2a1b3f80`) exposes HR employee, applicant, leave, and attendance operations as contextual Lua `script_env` bindings and registers destructive employee actions as human-in-the-loop (HITL) tools in `script_env`.

## Lifecycle & Dependencies

```mermaid
flowchart LR
    HR["lariv.hr<br/>(Provide + Register)"] --> R["RegisterPhase<br/>(Install)"]
    SE["lariv.script_env<br/>(Register)"] --> R
    R --> SB["15 contextual Lua bindings"]
    R --> HB["2 HITL tools"]
```

Plugin dependencies: `lariv.html_template`, `lariv.hr`, `lariv.script_env`.

## Bus Keys

| Key Path | Type | Stage | Description |
| :--- | :--- | :--- | :--- |
| `("script_env", "services", "register_contextual")` | `scriptenv.RegisterContextualFunc` | Register (read) | Registers the 15 HR Lua bindings (skipped if absent). |
| `("script_env", "services", "register_hitl")` | `scriptenv.RegisterHITLFunc` | Register (read) | Registers the 2 HITL tools (skipped if absent). |
| `("hr", "services", *)` | various `hr.*Func` / unnamed funcs | Call time (read) | Employee, ex-employee, applicant, preferences, leave, and attendance operations. |
| `("hr_leaves", "services", "leave_balances")` | `hrleaves.LeaveBalancesFunc` | Call time (read, optional) | Preferred source for `leave_journal_balances`; falls back to `hr.services.leave_journal_balances`. |
| `("users", "current_user")` | `func(context.Context) (int64, string, bool, bool)` | Call time (read, optional) | Default user ID when `user_id` / `approver_id` / `rejected_by_id` / `manager_id` is omitted. |

## Surface Area

- **Contextual Lua bindings (15)**:
  - Records & preferences: `get_employee`, `employee_for_user`, `get_ex_employee`, `get_applicant`, `get_hr_preferences`
  - Leaves: `leave_journal_balances`, `evaluate_due_leaves`, `managed_applicant_ids`, `user_is_leave_manager`, `approve_leave`, `revoke_leave_approval`, `reject_leave`, `revoke_leave_rejection`
  - Attendance: `punch_in`, `punch_out`
- **HITL tools (2)**: `delete_employee`, `terminate_employee`

## Examples

Verified in [example_test.go](./lib/example_test.go):

```go
app := &core.App{}
var scriptNames, hitlNames []string

app.SetItem(scriptenv.RegisterContextualFunc(func(name, _ string, _ func(scriptenv.Ctx) scriptenv.Binding) {
	scriptNames = append(scriptNames, name)
}), "script_env", "services", "register_contextual")
app.SetItem(scriptenv.RegisterHITLFunc(func(b scriptenv.HITLBinding) {
	hitlNames = append(hitlNames, b.Name)
}), "script_env", "services", "register_hitl")

_ = hrscriptenv.Install(app)
sort.Strings(scriptNames)
sort.Strings(hitlNames)
fmt.Println("script bindings:", len(scriptNames))
fmt.Println("hitl bindings:", hitlNames)
// Output:
// script bindings: 15
// hitl bindings: [delete_employee terminate_employee]
```

## Key Design Decisions

- **Optional registrars, late service lookup**: `Install` returns `nil` if either registrar is absent; individual services are resolved from the bus at invocation time.
- **Leave balance preference**: `leave_journal_balances` checks `hr_leaves.services.leave_balances` first and falls back to `hr.services.leave_journal_balances` even though `lariv.hr_leaves` is not declared in `GetPlugin().Dependencies`.
- **Timestamp & numeric conventions**: Datetimes format as RFC3339 using `usersLib.Location(app, c.Context)` (capturing the `Install`-time `app`), while date-only fields format as `2006-01-02`; `asInt64` truncates `float64` values.
- **Location parsing**: `punch_in` and `punch_out` pass a `*hr.LocationPoint` only when both `latitude` and `longitude` are present and numeric.
