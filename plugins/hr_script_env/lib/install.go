package lib

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/lariv-in/lariv/core"
	hr "github.com/lariv-in/lariv/plugins/hr/lib"
	pgdb "github.com/lariv-in/lariv/plugins/pgdb/lib"
	scriptenv "github.com/lariv-in/lariv/plugins/script_env/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
)

// Install registers core HR script_env bindings and HITL-gated sensitive/delete bindings.
func Install(app *core.App) error {
	if app == nil {
		return errors.New("app is nil")
	}
	installScriptBindings(app)
	return installHITLBindings(app)
}

func installScriptBindings(app *core.App) {
	regCtx, ok := app.GetItem[scriptenv.RegisterContextualFunc]("script_env", "services", "register_contextual")
	if !ok || regCtx == nil {
		return
	}

	// --- Employees (read/search) ---
	regCtx("get_employee", `get_employee({ id }) -> { id, user_id, employee_code, manager_id, schedule_id, name, mobile, email, verified, profile_complete, ... } | nil`, func(_ scriptenv.Ctx) scriptenv.Binding {
		return scriptenv.Func(func(c scriptenv.Ctx, args ...any) (any, error) {
			id, err := parseIDArg("get_employee", "employee", args)
			if err != nil {
				return nil, err
			}
			fn, ok := c.App.GetItem[hr.GetEmployeeFunc]("hr", "services", "get_employee")
			if !ok || fn == nil {
				return nil, errors.New("hr.services.get_employee not available")
			}
			e, found, err := fn(c.Context, id)
			if err != nil || !found {
				return nil, err
			}
			return employeeMap(c.App, usersLib.Location(app, c.Context), e), nil
		})
	})

	regCtx("employee_for_user", `employee_for_user({ user_id? }) -> { id, user_id, employee_code, manager_id, schedule_id, name, mobile, email, verified, profile_complete, ... } | nil`, func(_ scriptenv.Ctx) scriptenv.Binding {
		return scriptenv.Func(func(c scriptenv.Ctx, args ...any) (any, error) {
			uid := extractUserID(c, args)
			if uid <= 0 {
				return nil, errors.New("employee_for_user requires a positive user_id")
			}
			fn, ok := c.App.GetItem[hr.EmployeeForUserFunc]("hr", "services", "employee_for_user")
			if !ok || fn == nil {
				return nil, errors.New("hr.services.employee_for_user not available")
			}
			e, found, err := fn(c.Context, uid)
			if err != nil || !found {
				return nil, err
			}
			return employeeMap(c.App, usersLib.Location(app, c.Context), e), nil
		})
	})

	regCtx("search_employees", `search_employees({ query?, limit? }) -> { results: [{ id, user_id, employee_code, name, mobile, email, verified, profile_complete, ... }] }`, func(_ scriptenv.Ctx) scriptenv.Binding {
		return scriptenv.Func(func(c scriptenv.Ctx, args ...any) (any, error) {
			query, limit := parseSearchArgs(args)
			fn, ok := c.App.GetItem[hr.SearchEmployeesFunc]("hr", "services", "search_employees")
			if !ok || fn == nil {
				return nil, errors.New("hr.services.search_employees not available")
			}
			rows, err := fn(c.Context, query, limit)
			if err != nil {
				return nil, err
			}
			loc := usersLib.Location(app, c.Context)
			results := make([]map[string]any, 0, len(rows))
			for _, e := range rows {
				results = append(results, employeeMap(c.App, loc, e))
			}
			return map[string]any{"results": results}, nil
		})
	})

	regCtx("managed_applicant_ids", `managed_applicant_ids({ manager_id? }) -> { ids: [int] }`, func(_ scriptenv.Ctx) scriptenv.Binding {
		return scriptenv.Func(func(c scriptenv.Ctx, args ...any) (any, error) {
			var mid int64
			if len(args) > 0 && args[0] != nil {
				if obj, ok := args[0].(map[string]any); ok {
					mid, _ = asInt64(obj["manager_id"])
				}
			}
			if mid <= 0 {
				mid = currentUserID(c)
			}
			if mid <= 0 {
				return nil, errors.New("managed_applicant_ids requires a positive manager_id")
			}
			fn, ok := c.App.GetItem[hr.ManagedApplicantIDsFunc]("hr", "services", "managed_applicant_ids")
			if !ok || fn == nil {
				return nil, errors.New("hr.services.managed_applicant_ids not available")
			}
			ids, err := fn(c.Context, mid)
			if err != nil {
				return nil, err
			}
			return map[string]any{"ids": ids}, nil
		})
	})

	regCtx("user_is_leave_manager", `user_is_leave_manager({ user_id? }) -> bool`, func(_ scriptenv.Ctx) scriptenv.Binding {
		return scriptenv.Func(func(c scriptenv.Ctx, args ...any) (any, error) {
			uid := extractUserID(c, args)
			if uid <= 0 {
				return nil, errors.New("user_is_leave_manager requires a positive user_id")
			}
			fn, ok := c.App.GetItem[hr.UserIsLeaveManagerFunc]("hr", "services", "user_is_leave_manager")
			if !ok || fn == nil {
				return nil, errors.New("hr.services.user_is_leave_manager not available")
			}
			return fn(c.Context, uid)
		})
	})

	// --- Ex-employees (read/search) ---
	regCtx("get_ex_employee", `get_ex_employee({ id }) -> { id, created_at, user_id, name, mobile, email, terminated_at } | nil`, func(_ scriptenv.Ctx) scriptenv.Binding {
		return scriptenv.Func(func(c scriptenv.Ctx, args ...any) (any, error) {
			id, err := parseIDArg("get_ex_employee", "ex_employee", args)
			if err != nil {
				return nil, err
			}
			fn, ok := c.App.GetItem[hr.GetExEmployeeFunc]("hr", "services", "get_ex_employee")
			if !ok || fn == nil {
				return nil, errors.New("hr.services.get_ex_employee not available")
			}
			x, found, err := fn(c.Context, id)
			if err != nil || !found {
				return nil, err
			}
			return exEmployeeMap(x, usersLib.Location(app, c.Context)), nil
		})
	})

	regCtx("search_ex_employees", `search_ex_employees({ query?, limit? }) -> { results: [{ id, created_at, user_id, name, mobile, email, terminated_at }] }`, func(_ scriptenv.Ctx) scriptenv.Binding {
		return scriptenv.Func(func(c scriptenv.Ctx, args ...any) (any, error) {
			query, limit := parseSearchArgs(args)
			fn, ok := c.App.GetItem[hr.SearchExEmployeesFunc]("hr", "services", "search_ex_employees")
			if !ok || fn == nil {
				return nil, errors.New("hr.services.search_ex_employees not available")
			}
			rows, err := fn(c.Context, query, limit)
			if err != nil {
				return nil, err
			}
			loc := usersLib.Location(app, c.Context)
			results := make([]map[string]any, 0, len(rows))
			for _, x := range rows {
				results = append(results, exEmployeeMap(x, loc))
			}
			return map[string]any{"results": results}, nil
		})
	})

	// --- Applicants (read/search) ---
	regCtx("get_applicant", `get_applicant({ id }) -> { id, created_at, updated_at, user_id, name, mobile, email, date_of_birth, gender, resume_vnode_id, job_form_id, remarks, address, answers_json } | nil`, func(_ scriptenv.Ctx) scriptenv.Binding {
		return scriptenv.Func(func(c scriptenv.Ctx, args ...any) (any, error) {
			id, err := parseIDArg("get_applicant", "applicant", args)
			if err != nil {
				return nil, err
			}
			fn, ok := c.App.GetItem[hr.GetApplicantFunc]("hr", "services", "get_applicant")
			if !ok || fn == nil {
				return nil, errors.New("hr.services.get_applicant not available")
			}
			a, found, err := fn(c.Context, id)
			if err != nil || !found {
				return nil, err
			}
			return applicantMap(a, usersLib.Location(app, c.Context)), nil
		})
	})

	regCtx("search_applicants", `search_applicants({ query?, limit? }) -> { results: [{ id, created_at, updated_at, user_id, name, mobile, email, ... }] }`, func(_ scriptenv.Ctx) scriptenv.Binding {
		return scriptenv.Func(func(c scriptenv.Ctx, args ...any) (any, error) {
			query, limit := parseSearchArgs(args)
			fn, ok := c.App.GetItem[hr.SearchApplicantsFunc]("hr", "services", "search_applicants")
			if !ok || fn == nil {
				return nil, errors.New("hr.services.search_applicants not available")
			}
			rows, err := fn(c.Context, query, limit)
			if err != nil {
				return nil, err
			}
			loc := usersLib.Location(app, c.Context)
			results := make([]map[string]any, 0, len(rows))
			for _, a := range rows {
				results = append(results, applicantMap(a, loc))
			}
			return map[string]any{"results": results}, nil
		})
	})

	// --- Job forms (insensitive C/R/U/Search; delete is HITL) ---
	regCtx("get_job_form", `get_job_form({ id }) -> { id, created_at, updated_at, job_title, salary_range, experience_required, description, questions_json } | nil`, func(_ scriptenv.Ctx) scriptenv.Binding {
		return scriptenv.Func(func(c scriptenv.Ctx, args ...any) (any, error) {
			id, err := parseIDArg("get_job_form", "job_form", args)
			if err != nil {
				return nil, err
			}
			fn, ok := c.App.GetItem[hr.GetJobFormFunc]("hr", "services", "get_job_form")
			if !ok || fn == nil {
				return nil, errors.New("hr.services.get_job_form not available")
			}
			j, found, err := fn(c.Context, id)
			if err != nil || !found {
				return nil, err
			}
			return jobFormMap(j, usersLib.Location(app, c.Context)), nil
		})
	})

	regCtx("search_job_forms", `search_job_forms({ query?, limit? }) -> { results: [{ id, job_title, salary_range, experience_required, description, questions_json }] }`, func(_ scriptenv.Ctx) scriptenv.Binding {
		return scriptenv.Func(func(c scriptenv.Ctx, args ...any) (any, error) {
			query, limit := parseSearchArgs(args)
			fn, ok := c.App.GetItem[hr.SearchJobFormsFunc]("hr", "services", "search_job_forms")
			if !ok || fn == nil {
				return nil, errors.New("hr.services.search_job_forms not available")
			}
			rows, err := fn(c.Context, query, limit)
			if err != nil {
				return nil, err
			}
			loc := usersLib.Location(app, c.Context)
			results := make([]map[string]any, 0, len(rows))
			for _, j := range rows {
				results = append(results, jobFormMap(j, loc))
			}
			return map[string]any{"results": results}, nil
		})
	})

	regCtx("create_job_form", `create_job_form({ job_title, description, salary_range?, experience_required?, questions_json? }) -> { id, ... }`, func(_ scriptenv.Ctx) scriptenv.Binding {
		return scriptenv.Func(func(c scriptenv.Ctx, args ...any) (any, error) {
			obj, err := requireObjectArg("create_job_form", args)
			if err != nil {
				return nil, err
			}
			input, err := parseJobFormWrite(obj)
			if err != nil {
				return nil, err
			}
			fn, ok := c.App.GetItem[hr.CreateJobFormFunc]("hr", "services", "create_job_form")
			if !ok || fn == nil {
				return nil, errors.New("hr.services.create_job_form not available")
			}
			saved, err := fn(c.Context, input)
			if err != nil {
				return nil, err
			}
			return jobFormMap(saved, usersLib.Location(app, c.Context)), nil
		})
	})

	regCtx("update_job_form", `update_job_form({ id, job_title, description, salary_range?, experience_required?, questions_json? }) -> { id, ... }`, func(_ scriptenv.Ctx) scriptenv.Binding {
		return scriptenv.Func(func(c scriptenv.Ctx, args ...any) (any, error) {
			obj, err := requireObjectArg("update_job_form", args)
			if err != nil {
				return nil, err
			}
			id, ok := asInt64(obj["id"])
			if !ok || id <= 0 {
				return nil, errors.New("update_job_form requires a positive job_form id")
			}
			input, err := parseJobFormWrite(obj)
			if err != nil {
				return nil, err
			}
			fn, ok := c.App.GetItem[hr.UpdateJobFormFunc]("hr", "services", "update_job_form")
			if !ok || fn == nil {
				return nil, errors.New("hr.services.update_job_form not available")
			}
			saved, err := fn(c.Context, id, input)
			if err != nil {
				return nil, err
			}
			return jobFormMap(saved, usersLib.Location(app, c.Context)), nil
		})
	})

	// --- Preferences (read) ---
	regCtx("get_hr_preferences", `get_hr_preferences() -> { employee_id_format, attendance_range_meters, attendance_latitude, attendance_longitude, shift_duration, default_timezone, default_schedule_id }`, func(_ scriptenv.Ctx) scriptenv.Binding {
		return scriptenv.Func(func(c scriptenv.Ctx, _ ...any) (any, error) {
			fn, ok := c.App.GetItem[hr.GetPreferencesFunc]("hr", "services", "get_preferences")
			if !ok || fn == nil {
				return nil, errors.New("hr.services.get_preferences not available")
			}
			p, err := fn(c.Context)
			if err != nil {
				return nil, err
			}
			return preferencesMap(p), nil
		})
	})

	regCtx("get_leave_calc_preferences", `get_leave_calc_preferences() -> { timezone, casual: {...}, sick: {...}, privilege: {...} }`, func(_ scriptenv.Ctx) scriptenv.Binding {
		return scriptenv.Func(func(c scriptenv.Ctx, _ ...any) (any, error) {
			fn, ok := c.App.GetItem[hr.GetLeaveCalcPreferencesFunc]("hr", "services", "get_leave_calc_preferences")
			if !ok || fn == nil {
				return nil, errors.New("hr.services.get_leave_calc_preferences not available")
			}
			prefs, err := fn(c.Context)
			if err != nil {
				return nil, err
			}
			return leaveCalcPreferencesMap(prefs), nil
		})
	})
}

func installHITLBindings(app *core.App) error {
	regHITL, ok := app.GetItem[scriptenv.RegisterHITLFunc]("script_env", "services", "register_hitl")
	if !ok || regHITL == nil {
		return nil
	}

	bindings := []scriptenv.HITLBinding{
		{
			Name:   "create_employee",
			Doc:    "create_employee({ user_id, employee_code?, manager_id?, schedule_id?, verified?, present_address_id?, permanent_address_id?, base_salary?, hourly_wage?, date_of_joining?, probation_end_date?, ... }) -> { id, ... }  // requires an existing user_id and human approval; link addresses created via lariv.create_address",
			Format: formatCreateEmployeeHITL,
			Run: func(ctx context.Context, a *core.App, _ *int64, args []any) (any, error) {
				obj, err := requireObjectArg("create_employee", args)
				if err != nil {
					return nil, err
				}
				input, err := parseEmployeeWrite(obj, true)
				if err != nil {
					return nil, err
				}
				fn, ok := a.GetItem[hr.CreateEmployeeFunc]("hr", "services", "create_employee")
				if !ok || fn == nil {
					return nil, errors.New("hr.services.create_employee not available")
				}
				saved, err := fn(ctx, input)
				if err != nil {
					return nil, err
				}
				return employeeMap(a, usersLib.Location(a, ctx), saved), nil
			},
		},
		{
			Name:   "update_employee",
			Doc:    "update_employee({ id, employee_code?, manager_id?, schedule_id?, verified?, present_address_id?, permanent_address_id?, base_salary?, hourly_wage?, ..., clear_fields?: [string] }) -> { id, ... }  // partial update; requires human approval; clear_fields supports present_address_id and permanent_address_id",
			Format: formatUpdateEmployeeHITL,
			Run: func(ctx context.Context, a *core.App, _ *int64, args []any) (any, error) {
				obj, err := requireObjectArg("update_employee", args)
				if err != nil {
					return nil, err
				}
				id, ok := asInt64(obj["id"])
				if !ok || id <= 0 {
					return nil, errors.New("update_employee requires a positive employee id")
				}
				input, err := parseEmployeeWrite(obj, false)
				if err != nil {
					return nil, err
				}
				fn, ok := a.GetItem[hr.UpdateEmployeeFunc]("hr", "services", "update_employee")
				if !ok || fn == nil {
					return nil, errors.New("hr.services.update_employee not available")
				}
				saved, err := fn(ctx, id, input)
				if err != nil {
					return nil, err
				}
				return employeeMap(a, usersLib.Location(a, ctx), saved), nil
			},
		},
		{
			Name:   "delete_employee",
			Doc:    "delete_employee({ id }) -> { deleted, id }  // requires human approval. Permanently deletes an employee record.",
			Format: employeeHITLFormatter("delete_employee", "Delete employee", "Permanently deletes this employee record."),
			Run: func(ctx context.Context, a *core.App, _ *int64, args []any) (any, error) {
				id, err := parseIDArg("delete_employee", "employee", args)
				if err != nil {
					return nil, err
				}
				fn, ok := a.GetItem[hr.DeleteEmployeeFunc]("hr", "services", "delete_employee")
				if !ok || fn == nil {
					return nil, errors.New("hr.services.delete_employee not available")
				}
				if err := fn(ctx, id); err != nil {
					return nil, err
				}
				return map[string]any{"deleted": true, "id": id}, nil
			},
		},
		{
			Name:   "terminate_employee",
			Doc:    "terminate_employee({ id }) -> { terminated, id }  // requires human approval. Moves an employee to ex-employees.",
			Format: employeeHITLFormatter("terminate_employee", "Terminate employee", "Moves this employee to ex-employees."),
			Run: func(ctx context.Context, a *core.App, _ *int64, args []any) (any, error) {
				id, err := parseIDArg("terminate_employee", "employee", args)
				if err != nil {
					return nil, err
				}
				fn, ok := a.GetItem[hr.TerminateEmployeeFunc]("hr", "services", "terminate_employee")
				if !ok || fn == nil {
					return nil, errors.New("hr.services.terminate_employee not available")
				}
				if err := fn(ctx, id); err != nil {
					return nil, err
				}
				return map[string]any{"terminated": true, "id": id}, nil
			},
		},
		{
			Name:   "create_ex_employee",
			Doc:    "create_ex_employee({ user_id, name, mobile, email, terminated_at? }) -> { id, ... }  // requires human approval",
			Format: formatCreateExEmployeeHITL,
			Run: func(ctx context.Context, a *core.App, _ *int64, args []any) (any, error) {
				obj, err := requireObjectArg("create_ex_employee", args)
				if err != nil {
					return nil, err
				}
				input, err := parseExEmployeeWrite(obj, true)
				if err != nil {
					return nil, err
				}
				fn, ok := a.GetItem[hr.CreateExEmployeeFunc]("hr", "services", "create_ex_employee")
				if !ok || fn == nil {
					return nil, errors.New("hr.services.create_ex_employee not available")
				}
				saved, err := fn(ctx, input)
				if err != nil {
					return nil, err
				}
				return exEmployeeMap(saved, usersLib.Location(a, ctx)), nil
			},
		},
		{
			Name:   "update_ex_employee",
			Doc:    "update_ex_employee({ id, user_id?, name, mobile, email, terminated_at? }) -> { id, ... }  // requires human approval",
			Format: formatUpdateExEmployeeHITL,
			Run: func(ctx context.Context, a *core.App, _ *int64, args []any) (any, error) {
				obj, err := requireObjectArg("update_ex_employee", args)
				if err != nil {
					return nil, err
				}
				id, ok := asInt64(obj["id"])
				if !ok || id <= 0 {
					return nil, errors.New("update_ex_employee requires a positive ex_employee id")
				}
				input, err := parseExEmployeeWrite(obj, false)
				if err != nil {
					return nil, err
				}
				fn, ok := a.GetItem[hr.UpdateExEmployeeFunc]("hr", "services", "update_ex_employee")
				if !ok || fn == nil {
					return nil, errors.New("hr.services.update_ex_employee not available")
				}
				saved, err := fn(ctx, id, input)
				if err != nil {
					return nil, err
				}
				return exEmployeeMap(saved, usersLib.Location(a, ctx)), nil
			},
		},
		{
			Name:   "delete_ex_employee",
			Doc:    "delete_ex_employee({ id }) -> { deleted, id }  // requires human approval",
			Format: formatDeleteExEmployeeHITL,
			Run: func(ctx context.Context, a *core.App, _ *int64, args []any) (any, error) {
				id, err := parseIDArg("delete_ex_employee", "ex_employee", args)
				if err != nil {
					return nil, err
				}
				fn, ok := a.GetItem[hr.DeleteExEmployeeFunc]("hr", "services", "delete_ex_employee")
				if !ok || fn == nil {
					return nil, errors.New("hr.services.delete_ex_employee not available")
				}
				if err := fn(ctx, id); err != nil {
					return nil, err
				}
				return map[string]any{"deleted": true, "id": id}, nil
			},
		},
		{
			Name:   "create_applicant",
			Doc:    "create_applicant({ user_id, name, mobile, email, date_of_birth?, gender?, resume_vnode_id?, job_form_id?, remarks?, address?, answers_json? }) -> { id, ... }  // requires human approval",
			Format: formatCreateApplicantHITL,
			Run: func(ctx context.Context, a *core.App, _ *int64, args []any) (any, error) {
				obj, err := requireObjectArg("create_applicant", args)
				if err != nil {
					return nil, err
				}
				input, err := parseApplicantWrite(obj, true)
				if err != nil {
					return nil, err
				}
				fn, ok := a.GetItem[hr.CreateApplicantFunc]("hr", "services", "create_applicant")
				if !ok || fn == nil {
					return nil, errors.New("hr.services.create_applicant not available")
				}
				saved, err := fn(ctx, input)
				if err != nil {
					return nil, err
				}
				return applicantMap(saved, usersLib.Location(a, ctx)), nil
			},
		},
		{
			Name:   "update_applicant",
			Doc:    "update_applicant({ id, user_id?, name, mobile, email, date_of_birth?, gender?, resume_vnode_id?, job_form_id?, remarks?, address?, answers_json? }) -> { id, ... }  // requires human approval",
			Format: formatUpdateApplicantHITL,
			Run: func(ctx context.Context, a *core.App, _ *int64, args []any) (any, error) {
				obj, err := requireObjectArg("update_applicant", args)
				if err != nil {
					return nil, err
				}
				id, ok := asInt64(obj["id"])
				if !ok || id <= 0 {
					return nil, errors.New("update_applicant requires a positive applicant id")
				}
				input, err := parseApplicantWrite(obj, false)
				if err != nil {
					return nil, err
				}
				fn, ok := a.GetItem[hr.UpdateApplicantFunc]("hr", "services", "update_applicant")
				if !ok || fn == nil {
					return nil, errors.New("hr.services.update_applicant not available")
				}
				saved, err := fn(ctx, id, input)
				if err != nil {
					return nil, err
				}
				return applicantMap(saved, usersLib.Location(a, ctx)), nil
			},
		},
		{
			Name:   "delete_applicant",
			Doc:    "delete_applicant({ id }) -> { deleted, id }  // requires human approval",
			Format: formatDeleteApplicantHITL,
			Run: func(ctx context.Context, a *core.App, _ *int64, args []any) (any, error) {
				id, err := parseIDArg("delete_applicant", "applicant", args)
				if err != nil {
					return nil, err
				}
				fn, ok := a.GetItem[hr.DeleteApplicantFunc]("hr", "services", "delete_applicant")
				if !ok || fn == nil {
					return nil, errors.New("hr.services.delete_applicant not available")
				}
				if err := fn(ctx, id); err != nil {
					return nil, err
				}
				return map[string]any{"deleted": true, "id": id}, nil
			},
		},
		{
			Name:   "delete_job_form",
			Doc:    "delete_job_form({ id }) -> { deleted, id }  // requires human approval",
			Format: formatDeleteJobFormHITL,
			Run: func(ctx context.Context, a *core.App, _ *int64, args []any) (any, error) {
				id, err := parseIDArg("delete_job_form", "job_form", args)
				if err != nil {
					return nil, err
				}
				fn, ok := a.GetItem[hr.DeleteJobFormFunc]("hr", "services", "delete_job_form")
				if !ok || fn == nil {
					return nil, errors.New("hr.services.delete_job_form not available")
				}
				if err := fn(ctx, id); err != nil {
					return nil, err
				}
				return map[string]any{"deleted": true, "id": id}, nil
			},
		},
		{
			Name:   "update_hr_preferences",
			Doc:    "update_hr_preferences({ employee_id_format?, attendance_range_meters?, attendance_latitude?, attendance_longitude?, shift_duration?, default_timezone?, default_schedule_id? }) -> { ... }  // partial update; requires human approval",
			Format: formatUpdateHRPreferencesHITL,
			Run: func(ctx context.Context, a *core.App, _ *int64, args []any) (any, error) {
				obj, err := requireObjectArg("update_hr_preferences", args)
				if err != nil {
					return nil, err
				}
				getFn, ok := a.GetItem[hr.GetPreferencesFunc]("hr", "services", "get_preferences")
				if !ok || getFn == nil {
					return nil, errors.New("hr.services.get_preferences not available")
				}
				saveFn, ok := a.GetItem[hr.SavePreferencesFunc]("hr", "services", "save_preferences")
				if !ok || saveFn == nil {
					return nil, errors.New("hr.services.save_preferences not available")
				}
				cur, err := getFn(ctx)
				if err != nil {
					return nil, err
				}
				next, err := applyPreferencesPatch(cur, obj)
				if err != nil {
					return nil, err
				}
				if err := saveFn(ctx, next); err != nil {
					return nil, err
				}
				return preferencesMap(next), nil
			},
		},
		{
			Name:   "update_leave_calc_preferences",
			Doc:    "update_leave_calc_preferences({ timezone?, casual?: { leave_allocated?, schedule_kind?, month?, day_spec? }, sick?: { leave_allocated?, schedule_kind?, month?, day_spec? }, privilege?: { consecutive_required?, leave_allocated? } }) -> { ... }  // partial update; requires human approval",
			Format: formatUpdateLeaveCalcPreferencesHITL,
			Run: func(ctx context.Context, a *core.App, _ *int64, args []any) (any, error) {
				obj, err := requireObjectArg("update_leave_calc_preferences", args)
				if err != nil {
					return nil, err
				}
				getFn, ok := a.GetItem[hr.GetLeaveCalcPreferencesFunc]("hr", "services", "get_leave_calc_preferences")
				if !ok || getFn == nil {
					return nil, errors.New("hr.services.get_leave_calc_preferences not available")
				}
				saveFn, ok := a.GetItem[hr.SaveLeaveCalcPreferencesFunc]("hr", "services", "save_leave_calc_preferences")
				if !ok || saveFn == nil {
					return nil, errors.New("hr.services.save_leave_calc_preferences not available")
				}
				cur, err := getFn(ctx)
				if err != nil {
					return nil, err
				}
				input := mergeLeaveCalcPreferencesInput(cur, obj)
				if err := saveFn(ctx, input); err != nil {
					return nil, err
				}
				updated, err := getFn(ctx)
				if err != nil {
					return nil, err
				}
				return leaveCalcPreferencesMap(updated), nil
			},
		},
	}

	for _, b := range bindings {
		if err := regHITL(b); err != nil {
			return err
		}
	}
	return nil
}

// --- Parsing helpers ---

func parseEmployeeWrite(obj map[string]any, isCreate bool) (hr.EmployeeWrite, error) {
	var out hr.EmployeeWrite
	if uid, ok := asInt64(obj["user_id"]); ok && uid > 0 {
		out.UserID = uid
	}
	if isCreate && out.UserID <= 0 {
		return hr.EmployeeWrite{}, errors.New("create_employee requires a positive existing user_id")
	}
	out.EmployeeCode = optStrPtr(obj, "employee_code")
	out.ManagerID = optInt64Ptr(obj, "manager_id")
	out.ScheduleID = optInt64Ptr(obj, "schedule_id")
	out.Verified = optBoolPtr(obj, "verified")
	out.FathersName = optStrPtr(obj, "fathers_name")
	dob, err := optDatePtr(obj, "date_of_birth")
	if err != nil {
		return hr.EmployeeWrite{}, err
	}
	out.DateOfBirth = dob
	out.Gender = optStrPtr(obj, "gender")
	out.MaritalStatus = optStrPtr(obj, "marital_status")
	out.Nationality = optStrPtr(obj, "nationality")
	out.IsDisabled = optBoolPtr(obj, "is_disabled")
	out.DisabilityType = optStrPtr(obj, "disability_type")
	out.PhotographVNodeID = optInt64Ptr(obj, "photograph_vnode_id")
	out.BloodGroup = optStrPtr(obj, "blood_group")
	out.IdentificationMark = optStrPtr(obj, "identification_mark")
	out.PresentAddressID = optInt64Ptr(obj, "present_address_id")
	out.PresentAddress = optStrPtr(obj, "present_address")
	out.PresentPinCode = optStrPtr(obj, "present_pin_code")
	out.PermanentAddressID = optInt64Ptr(obj, "permanent_address_id")
	out.PermanentAddress = optStrPtr(obj, "permanent_address")
	out.PermanentPinCode = optStrPtr(obj, "permanent_pin_code")
	out.EmergencyContactName = optStrPtr(obj, "emergency_contact_name")
	out.EmergencyContactRelation = optStrPtr(obj, "emergency_contact_relation")
	if s := optStrPtr(obj, "emergency_contact_mobile"); s != nil {
		p := pgdb.PhoneNumber(*s)
		out.EmergencyContactMobile = &p
	}
	out.PFNumber = optStrPtr(obj, "pf_number")
	out.AadharNumber = optStrPtr(obj, "aadhar_number")
	out.PANNumber = optStrPtr(obj, "pan_number")
	out.AadharVNodeID = optInt64Ptr(obj, "aadhar_vnode_id")
	out.PANVNodeID = optInt64Ptr(obj, "pan_vnode_id")
	out.PassportVNodeID = optInt64Ptr(obj, "passport_vnode_id")
	out.ResumeVNodeID = optInt64Ptr(obj, "resume_vnode_id")
	out.AccountHolderName = optStrPtr(obj, "account_holder_name")
	out.AccountNumber = optStrPtr(obj, "account_number")
	out.AccountIFSCCode = optStrPtr(obj, "account_ifsc_code")
	out.AccountType = optStrPtr(obj, "account_type")
	out.Qualifications = optStrPtr(obj, "qualifications")
	doj, err := optDatePtr(obj, "date_of_joining")
	if err != nil {
		return hr.EmployeeWrite{}, err
	}
	out.DateOfJoining = doj
	ped, err := optDatePtr(obj, "probation_end_date")
	if err != nil {
		return hr.EmployeeWrite{}, err
	}
	out.ProbationEndDate = ped
	out.BaseSalary = optStrPtr(obj, "base_salary")
	out.HourlyWage = optStrPtr(obj, "hourly_wage")
	if raw, ok := obj["clear_fields"].([]any); ok {
		for _, item := range raw {
			if s, ok := item.(string); ok && strings.TrimSpace(s) != "" {
				out.ClearFields = append(out.ClearFields, strings.TrimSpace(s))
			}
		}
	}
	return out, nil
}

func parseExEmployeeWrite(obj map[string]any, isCreate bool) (hr.ExEmployeeWrite, error) {
	uid, _ := asInt64(obj["user_id"])
	if isCreate && uid <= 0 {
		return hr.ExEmployeeWrite{}, errors.New("create_ex_employee requires a positive user_id")
	}
	name, _ := obj["name"].(string)
	mobile, _ := obj["mobile"].(string)
	email, _ := obj["email"].(string)
	if strings.TrimSpace(name) == "" || strings.TrimSpace(mobile) == "" || strings.TrimSpace(email) == "" {
		return hr.ExEmployeeWrite{}, errors.New("name, mobile, and email are required")
	}
	termAt, err := optDateTimePtr(obj, "terminated_at")
	if err != nil {
		return hr.ExEmployeeWrite{}, err
	}
	return hr.ExEmployeeWrite{
		UserID:       uid,
		Name:         strings.TrimSpace(name),
		Mobile:       pgdb.PhoneNumber(strings.TrimSpace(mobile)),
		Email:        strings.TrimSpace(email),
		TerminatedAt: termAt,
	}, nil
}

func parseApplicantWrite(obj map[string]any, isCreate bool) (hr.ApplicantWrite, error) {
	uid, _ := asInt64(obj["user_id"])
	if isCreate && uid <= 0 {
		return hr.ApplicantWrite{}, errors.New("create_applicant requires a positive user_id")
	}
	name, _ := obj["name"].(string)
	mobile, _ := obj["mobile"].(string)
	email, _ := obj["email"].(string)
	if strings.TrimSpace(name) == "" || strings.TrimSpace(mobile) == "" || strings.TrimSpace(email) == "" {
		return hr.ApplicantWrite{}, errors.New("name, mobile, and email are required")
	}
	dob, err := optDatePtr(obj, "date_of_birth")
	if err != nil {
		return hr.ApplicantWrite{}, err
	}
	return hr.ApplicantWrite{
		UserID:        uid,
		Name:          strings.TrimSpace(name),
		Mobile:        pgdb.PhoneNumber(strings.TrimSpace(mobile)),
		Email:         strings.TrimSpace(email),
		DateOfBirth:   dob,
		Gender:        optStrPtr(obj, "gender"),
		ResumeVNodeID: optInt64Ptr(obj, "resume_vnode_id"),
		JobFormID:     optInt64Ptr(obj, "job_form_id"),
		Remarks:       optStrPtr(obj, "remarks"),
		Address:       optStrPtr(obj, "address"),
		AnswersJSON:   optStrPtr(obj, "answers_json"),
	}, nil
}

func parseJobFormWrite(obj map[string]any) (hr.JobFormWrite, error) {
	title, _ := obj["job_title"].(string)
	desc, _ := obj["description"].(string)
	if strings.TrimSpace(title) == "" {
		return hr.JobFormWrite{}, errors.New("job_title is required")
	}
	if strings.TrimSpace(desc) == "" {
		return hr.JobFormWrite{}, errors.New("description is required")
	}
	return hr.JobFormWrite{
		JobTitle:           strings.TrimSpace(title),
		Description:        strings.TrimSpace(desc),
		SalaryRange:        optStrPtr(obj, "salary_range"),
		ExperienceRequired: optStrPtr(obj, "experience_required"),
		QuestionsJSON:      optStrPtr(obj, "questions_json"),
	}, nil
}

func applyPreferencesPatch(cur hr.Preferences, obj map[string]any) (hr.Preferences, error) {
	if raw, ok := obj["employee_id_format"]; ok {
		if raw == nil {
			cur.EmployeeIDFormat = nil
		} else if s, ok := raw.(string); ok {
			t := strings.TrimSpace(s)
			if t == "" {
				cur.EmployeeIDFormat = nil
			} else {
				cur.EmployeeIDFormat = &t
			}
		}
	}
	if raw, ok := obj["attendance_range_meters"]; ok {
		if raw == nil {
			cur.AttendanceRangeMeters = nil
		} else if v, ok := asFloat64(raw); ok {
			cur.AttendanceRangeMeters = &v
		} else {
			return hr.Preferences{}, errors.New("attendance_range_meters must be numeric or null")
		}
	}
	if raw, ok := obj["attendance_latitude"]; ok {
		if raw == nil {
			cur.AttendanceLatitude = nil
		} else if v, ok := asFloat64(raw); ok {
			cur.AttendanceLatitude = &v
		} else {
			return hr.Preferences{}, errors.New("attendance_latitude must be numeric or null")
		}
	}
	if raw, ok := obj["attendance_longitude"]; ok {
		if raw == nil {
			cur.AttendanceLongitude = nil
		} else if v, ok := asFloat64(raw); ok {
			cur.AttendanceLongitude = &v
		} else {
			return hr.Preferences{}, errors.New("attendance_longitude must be numeric or null")
		}
	}
	if raw, ok := obj["shift_duration"]; ok {
		if raw == nil {
			cur.ShiftDuration = nil
		} else if s, ok := raw.(string); ok {
			t := strings.TrimSpace(s)
			if t == "" {
				cur.ShiftDuration = nil
			} else {
				d, err := time.ParseDuration(t)
				if err != nil {
					return hr.Preferences{}, fmt.Errorf("invalid shift_duration: %w", err)
				}
				cur.ShiftDuration = &d
			}
		} else {
			return hr.Preferences{}, errors.New("shift_duration must be a duration string (e.g. 8h) or null")
		}
	}
	if raw, ok := obj["default_timezone"]; ok {
		if raw == nil {
			cur.DefaultTimezone = nil
		} else if s, ok := raw.(string); ok {
			t := strings.TrimSpace(s)
			cur.DefaultTimezone = &t
		}
	}
	if raw, ok := obj["default_schedule_id"]; ok {
		if raw == nil {
			cur.DefaultScheduleID = nil
		} else if v, ok := asInt64(raw); ok && v > 0 {
			cur.DefaultScheduleID = &v
		} else {
			return hr.Preferences{}, errors.New("default_schedule_id must be a positive integer or null")
		}
	}
	return cur, nil
}

func mergeLeaveCalcPreferencesInput(cur [3]hr.LeaveCalcPreference, obj map[string]any) hr.LeaveCalcPreferencesInput {
	monthStr := func(m *int) string {
		if m == nil {
			return "1"
		}
		return strconv.Itoa(*m)
	}
	in := hr.LeaveCalcPreferencesInput{
		Timezone:                     cur[0].Timezone,
		CasualLeaveAllocated:         strconv.FormatInt(cur[0].LeaveAllocated, 10),
		CasualScheduleKind:           cur[0].ScheduleKind,
		CasualMonth:                  monthStr(cur[0].Month),
		CasualDay:                    cur[0].DaySpec,
		SickLeaveAllocated:           strconv.FormatInt(cur[1].LeaveAllocated, 10),
		SickScheduleKind:             cur[1].ScheduleKind,
		SickMonth:                    monthStr(cur[1].Month),
		SickDay:                      cur[1].DaySpec,
		PrivilegeConsecutiveRequired: strconv.FormatInt(cur[2].ConsecutiveRequired, 10),
		PrivilegeLeaveAllocated:      strconv.FormatInt(cur[2].LeaveAllocated, 10),
	}
	if tz, ok := obj["timezone"].(string); ok && strings.TrimSpace(tz) != "" {
		in.Timezone = strings.TrimSpace(tz)
	}
	if m, ok := obj["casual"].(map[string]any); ok {
		if v, ok := asInt64(m["leave_allocated"]); ok {
			in.CasualLeaveAllocated = strconv.FormatInt(v, 10)
		}
		if s, ok := m["schedule_kind"].(string); ok && strings.TrimSpace(s) != "" {
			in.CasualScheduleKind = strings.TrimSpace(s)
		}
		if v, ok := asInt64(m["month"]); ok {
			in.CasualMonth = strconv.FormatInt(v, 10)
		}
		if s, ok := m["day_spec"].(string); ok && strings.TrimSpace(s) != "" {
			in.CasualDay = strings.TrimSpace(s)
		} else if v, ok := asInt64(m["day_spec"]); ok {
			in.CasualDay = strconv.FormatInt(v, 10)
		}
	}
	if m, ok := obj["sick"].(map[string]any); ok {
		if v, ok := asInt64(m["leave_allocated"]); ok {
			in.SickLeaveAllocated = strconv.FormatInt(v, 10)
		}
		if s, ok := m["schedule_kind"].(string); ok && strings.TrimSpace(s) != "" {
			in.SickScheduleKind = strings.TrimSpace(s)
		}
		if v, ok := asInt64(m["month"]); ok {
			in.SickMonth = strconv.FormatInt(v, 10)
		}
		if s, ok := m["day_spec"].(string); ok && strings.TrimSpace(s) != "" {
			in.SickDay = strings.TrimSpace(s)
		} else if v, ok := asInt64(m["day_spec"]); ok {
			in.SickDay = strconv.FormatInt(v, 10)
		}
	}
	if m, ok := obj["privilege"].(map[string]any); ok {
		if v, ok := asInt64(m["consecutive_required"]); ok {
			in.PrivilegeConsecutiveRequired = strconv.FormatInt(v, 10)
		}
		if v, ok := asInt64(m["leave_allocated"]); ok {
			in.PrivilegeLeaveAllocated = strconv.FormatInt(v, 10)
		}
	}
	return in
}

// --- Map converters ---

func employeeMap(app *core.App, loc *time.Location, e hr.Employee) map[string]any {
	complete := hr.EmployeeProfileComplete(e)
	if fn, ok := app.GetItem[hr.EmployeeProfileCompleteFunc]("hr", "services", "employee_profile_complete"); ok && fn != nil {
		complete = fn(e)
	}
	return map[string]any{
		"id":                         e.ID,
		"created_at":                 formatTimePtr(e.CreatedAt, loc),
		"updated_at":                 formatTimePtr(e.UpdatedAt, loc),
		"user_id":                    e.UserID,
		"employee_code":              e.EmployeeCode,
		"manager_id":                 derefInt64(e.ManagerID),
		"schedule_id":                derefInt64(e.ScheduleID),
		"name":                       e.User.Name,
		"mobile":                     string(e.User.Phone),
		"email":                      derefStr(e.User.Email),
		"verified":                   e.Verified,
		"profile_complete":           complete,
		"fathers_name":               derefStr(e.FathersName),
		"date_of_birth":              formatDatePtr(e.DateOfBirth),
		"gender":                     derefStr(e.Gender),
		"marital_status":             derefStr(e.MaritalStatus),
		"nationality":                derefStr(e.Nationality),
		"is_disabled":                derefBool(e.IsDisabled),
		"disability_type":            derefStr(e.DisabilityType),
		"photograph_vnode_id":        derefInt64(e.PhotographVNodeID),
		"blood_group":                derefStr(e.BloodGroup),
		"identification_mark":        derefStr(e.IdentificationMark),
		"present_address_id":         derefInt64(e.PresentAddressID),
		"present_address":            derefStr(e.PresentAddress),
		"present_address_line_2":     optNonEmptyStr(e.PresentAddr.Line2),
		"present_address_landmark":   optNonEmptyStr(e.PresentAddr.Landmark),
		"present_address_city":       optNonEmptyStr(e.PresentAddr.City),
		"present_pin_code":           derefStr(e.PresentPinCode),
		"present_district":           optNonEmptyStr(e.PresentAddr.District),
		"present_state_name":         optNonEmptyStr(e.PresentAddr.StateName),
		"permanent_address_id":       derefInt64(e.PermanentAddressID),
		"permanent_address":          derefStr(e.PermanentAddress),
		"permanent_address_line_2":   optNonEmptyStr(e.PermanentAddr.Line2),
		"permanent_address_landmark": optNonEmptyStr(e.PermanentAddr.Landmark),
		"permanent_address_city":     optNonEmptyStr(e.PermanentAddr.City),
		"permanent_pin_code":         derefStr(e.PermanentPinCode),
		"permanent_district":         optNonEmptyStr(e.PermanentAddr.District),
		"permanent_state_name":       optNonEmptyStr(e.PermanentAddr.StateName),
		"emergency_contact_name":     derefStr(e.EmergencyContactName),
		"emergency_contact_relation": derefStr(e.EmergencyContactRelation),
		"emergency_contact_mobile":   derefPhone(e.EmergencyContactMobile),
		"pf_number":                  derefStr(e.PFNumber),
		"aadhar_number":              derefStr(e.AadharNumber),
		"pan_number":                 derefStr(e.PANNumber),
		"aadhar_vnode_id":            derefInt64(e.AadharVNodeID),
		"pan_vnode_id":               derefInt64(e.PANVNodeID),
		"passport_vnode_id":          derefInt64(e.PassportVNodeID),
		"resume_vnode_id":            derefInt64(e.ResumeVNodeID),
		"account_holder_name":        derefStr(e.AccountHolderName),
		"account_number":             derefStr(e.AccountNumber),
		"account_ifsc_code":          derefStr(e.AccountIFSCCode),
		"account_type":               derefStr(e.AccountType),
		"qualifications":             derefStr(e.Qualifications),
		"date_of_joining":            formatDatePtr(e.DateOfJoining),
		"probation_end_date":         formatDatePtr(e.ProbationEndDate),
		"base_salary":                derefStr(e.BaseSalary),
		"hourly_wage":                derefStr(e.HourlyWage),
	}
}

func exEmployeeMap(x hr.ExEmployee, loc *time.Location) map[string]any {
	return map[string]any{
		"id":            x.ID,
		"created_at":    formatTimePtr(x.CreatedAt, loc),
		"user_id":       x.UserID,
		"name":          x.Name,
		"mobile":        string(x.Mobile),
		"email":         x.Email,
		"terminated_at": x.TerminatedAt.In(loc).Format(time.RFC3339),
	}
}

func applicantMap(a hr.Applicant, loc *time.Location) map[string]any {
	return map[string]any{
		"id":              a.ID,
		"created_at":      formatTimePtr(a.CreatedAt, loc),
		"updated_at":      formatTimePtr(a.UpdatedAt, loc),
		"user_id":         a.UserID,
		"name":            a.Name,
		"mobile":          string(a.Mobile),
		"email":           a.Email,
		"date_of_birth":   formatDatePtr(a.DateOfBirth),
		"gender":          derefStr(a.Gender),
		"resume_vnode_id": derefInt64(a.ResumeVNodeID),
		"job_form_id":     derefInt64(a.JobFormID),
		"remarks":         derefStr(a.Remarks),
		"address":         derefStr(a.Address),
		"answers_json":    a.AnswersJSON,
	}
}

func jobFormMap(j hr.JobForm, loc *time.Location) map[string]any {
	return map[string]any{
		"id":                  j.ID,
		"created_at":          formatTimePtr(j.CreatedAt, loc),
		"updated_at":          formatTimePtr(j.UpdatedAt, loc),
		"job_title":           j.JobTitle,
		"salary_range":        derefStr(j.SalaryRange),
		"experience_required": derefStr(j.ExperienceRequired),
		"description":         j.Description,
		"questions_json":      j.QuestionsJSON,
	}
}

func preferencesMap(p hr.Preferences) map[string]any {
	return map[string]any{
		"employee_id_format":      derefStr(p.EmployeeIDFormat),
		"attendance_range_meters": derefFloat(p.AttendanceRangeMeters),
		"attendance_latitude":     derefFloat(p.AttendanceLatitude),
		"attendance_longitude":    derefFloat(p.AttendanceLongitude),
		"shift_duration":          formatDurationPtr(p.ShiftDuration),
		"default_timezone":        derefStr(p.DefaultTimezone),
		"default_schedule_id":     derefInt64(p.DefaultScheduleID),
	}
}

func leaveCalcPreferencesMap(prefs [3]hr.LeaveCalcPreference) map[string]any {
	one := func(p hr.LeaveCalcPreference) map[string]any {
		var m any
		if p.Month != nil {
			m = *p.Month
		}
		return map[string]any{
			"leave_type":           p.LeaveType,
			"consecutive_required": p.ConsecutiveRequired,
			"leave_allocated":      p.LeaveAllocated,
			"schedule_kind":        p.ScheduleKind,
			"month":                m,
			"day_spec":             p.DaySpec,
			"timezone":             p.Timezone,
		}
	}
	return map[string]any{
		"timezone":  prefs[0].Timezone,
		"casual":    one(prefs[0]),
		"sick":      one(prefs[1]),
		"privilege": one(prefs[2]),
	}
}

// --- Generic helpers ---

func currentUserID(c scriptenv.Ctx) int64 {
	if fn, ok := c.App.GetItem[func(context.Context) (int64, string, bool, bool)]("users", "current_user"); ok && fn != nil {
		if uid, _, _, ok := fn(c.Context); ok && uid > 0 {
			return uid
		}
	}
	return 0
}

func extractUserID(c scriptenv.Ctx, args []any) int64 {
	if len(args) > 0 && args[0] != nil {
		if obj, ok := args[0].(map[string]any); ok {
			if uid, ok := asInt64(obj["user_id"]); ok && uid > 0 {
				return uid
			}
		}
	}
	return currentUserID(c)
}

func requireObjectArg(name string, args []any) (map[string]any, error) {
	if len(args) < 1 || args[0] == nil {
		return nil, fmt.Errorf("%s requires an object argument", name)
	}
	m, ok := args[0].(map[string]any)
	if !ok {
		return nil, fmt.Errorf("%s requires an object argument", name)
	}
	return m, nil
}

func parseIDArg(name, noun string, args []any) (int64, error) {
	obj, err := requireObjectArg(name, args)
	if err != nil {
		return 0, err
	}
	id, ok := asInt64(obj["id"])
	if !ok || id <= 0 {
		return 0, fmt.Errorf("%s requires a positive %s id", name, noun)
	}
	return id, nil
}

func parseSearchArgs(args []any) (string, int) {
	var query string
	limit := 20
	if len(args) > 0 && args[0] != nil {
		if obj, ok := args[0].(map[string]any); ok {
			query, _ = obj["query"].(string)
			if v, exists := obj["limit"]; exists && v != nil {
				if l, ok := asInt64(v); ok && l > 0 {
					if l > 50 {
						l = 50
					}
					limit = int(l)
				}
			}
		}
	}
	return query, limit
}

func optStrPtr(obj map[string]any, key string) *string {
	v, exists := obj[key]
	if !exists || v == nil {
		return nil
	}
	s, ok := v.(string)
	if !ok {
		return nil
	}
	return &s
}

func optInt64Ptr(obj map[string]any, key string) *int64 {
	v, exists := obj[key]
	if !exists || v == nil {
		return nil
	}
	n, ok := asInt64(v)
	if !ok || n <= 0 {
		return nil
	}
	return &n
}

func optBoolPtr(obj map[string]any, key string) *bool {
	v, exists := obj[key]
	if !exists || v == nil {
		return nil
	}
	b, ok := v.(bool)
	if !ok {
		return nil
	}
	return &b
}

func optDatePtr(obj map[string]any, key string) (*time.Time, error) {
	v, exists := obj[key]
	if !exists || v == nil {
		return nil, nil
	}
	s, ok := v.(string)
	if !ok {
		return nil, fmt.Errorf("%s must be a YYYY-MM-DD string", key)
	}
	trimmed := strings.TrimSpace(s)
	if trimmed == "" {
		return nil, nil
	}
	t, err := time.Parse("2006-01-02", trimmed)
	if err != nil {
		return nil, fmt.Errorf("%s must be YYYY-MM-DD", key)
	}
	u := t.UTC()
	return &u, nil
}

func optDateTimePtr(obj map[string]any, key string) (*time.Time, error) {
	v, exists := obj[key]
	if !exists || v == nil {
		return nil, nil
	}
	s, ok := v.(string)
	if !ok {
		return nil, fmt.Errorf("%s must be an RFC3339 datetime string", key)
	}
	trimmed := strings.TrimSpace(s)
	if trimmed == "" {
		return nil, nil
	}
	for _, layout := range []string{time.RFC3339, "2006-01-02T15:04:05", "2006-01-02T15:04", "2006-01-02"} {
		if t, err := time.Parse(layout, trimmed); err == nil {
			u := t.UTC()
			return &u, nil
		}
	}
	return nil, fmt.Errorf("%s must be RFC3339 or YYYY-MM-DDTHH:MM", key)
}

func asInt64(v any) (int64, bool) {
	switch n := v.(type) {
	case int:
		return int64(n), true
	case int64:
		return n, true
	case float64:
		return int64(n), true
	default:
		return 0, false
	}
}

func asFloat64(v any) (float64, bool) {
	switch n := v.(type) {
	case float64:
		return n, true
	case int:
		return float64(n), true
	case int64:
		return float64(n), true
	default:
		return 0, false
	}
}

func derefStr(p *string) any {
	if p == nil {
		return nil
	}
	return *p
}

func optNonEmptyStr(s string) any {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	return s
}

func derefPhone(p *pgdb.PhoneNumber) any {
	if p == nil {
		return nil
	}
	return string(*p)
}

func derefInt64(p *int64) any {
	if p == nil {
		return nil
	}
	return *p
}

func derefFloat(p *float64) any {
	if p == nil {
		return nil
	}
	return *p
}

func derefBool(p *bool) any {
	if p == nil {
		return nil
	}
	return *p
}

func formatDatePtr(t *time.Time) any {
	if t == nil {
		return nil
	}
	return t.Format("2006-01-02")
}

func formatTimePtr(t *time.Time, loc *time.Location) any {
	if t == nil {
		return nil
	}
	return t.In(loc).Format(time.RFC3339)
}

func formatDurationPtr(d *time.Duration) any {
	if d == nil {
		return nil
	}
	return d.String()
}
