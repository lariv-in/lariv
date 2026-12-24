package lib

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/lariv-in/lariv/core"
	hr "github.com/lariv-in/lariv/plugins/hr/lib"
	pgdb "github.com/lariv-in/lariv/plugins/pgdb/lib"
	hrleaves "github.com/lariv-in/lariv/plugins/hr_leaves/lib"
	scriptenv "github.com/lariv-in/lariv/plugins/script_env/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
)

// Install registers HR bindings in script_env and HITL-gated destructive bindings in script_env.
func Install(app *core.App) error {
	if app == nil {
		return errors.New("app is nil")
	}
	installScriptBindings(app)
	if err := installHITLBindings(app); err != nil {
		return err
	}
	return nil
}

func installScriptBindings(app *core.App) {
	regCtx, ok := app.GetItem[scriptenv.RegisterContextualFunc]("script_env", "services", "register_contextual")
	if !ok || regCtx == nil {
		return
	}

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

	regCtx("employee_for_user", `employee_for_user({ user_id }) -> { id, user_id, employee_code, manager_id, schedule_id, name, mobile, email, verified, profile_complete, ... } | nil`, func(_ scriptenv.Ctx) scriptenv.Binding {
		return scriptenv.Func(func(c scriptenv.Ctx, args ...any) (any, error) {
			obj, err := requireObjectArg("employee_for_user", args)
			if err != nil {
				return nil, err
			}
			uid, ok := asInt64(obj["user_id"])
			if !ok || uid <= 0 {
				uid = currentUserID(c)
			}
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
			loc := usersLib.Location(app, c.Context)
			return map[string]any{
				"id":            x.ID,
				"created_at":    formatTimePtr(x.CreatedAt, loc),
				"user_id":       x.UserID,
				"name":          x.Name,
				"mobile":        string(x.Mobile),
				"email":         x.Email,
				"terminated_at": x.TerminatedAt.In(loc).Format(time.RFC3339),
			}, nil
		})
	})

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
			loc := usersLib.Location(app, c.Context)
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
			}, nil
		})
	})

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
			return map[string]any{
				"employee_id_format":      derefStr(p.EmployeeIDFormat),
				"attendance_range_meters": derefFloat(p.AttendanceRangeMeters),
				"attendance_latitude":     derefFloat(p.AttendanceLatitude),
				"attendance_longitude":    derefFloat(p.AttendanceLongitude),
				"shift_duration":          formatDurationPtr(p.ShiftDuration),
				"default_timezone":        derefStr(p.DefaultTimezone),
				"default_schedule_id":     derefInt64(p.DefaultScheduleID),
			}, nil
		})
	})

	regCtx("leave_journal_balances", `leave_journal_balances({ user_id? }) -> { <code: balance> }`, func(_ scriptenv.Ctx) scriptenv.Binding {
		return scriptenv.Func(func(c scriptenv.Ctx, args ...any) (any, error) {
			uid := extractUserID(c, args)
			if uid <= 0 {
				return nil, errors.New("leave_journal_balances requires a positive user_id")
			}
			if fn, ok := c.App.GetItem[hrleaves.LeaveBalancesFunc]("hr_leaves", "services", "leave_balances"); ok && fn != nil {
				bals, err := fn(c.Context, uid)
				if err != nil {
					return nil, err
				}
				out := make(map[string]any, len(bals))
				for _, b := range bals {
					out[b.Code] = b.Balance
				}
				return out, nil
			}
			fn, ok := c.App.GetItem[hr.LeaveJournalBalancesFunc]("hr", "services", "leave_journal_balances")
			if !ok || fn == nil {
				return nil, errors.New("hr_leaves.services.leave_balances not available")
			}
			b, err := fn(c.Context, uid)
			if err != nil {
				return nil, err
			}
			out := make(map[string]any, len(b))
			for k, v := range b {
				out[k] = v
			}
			return out, nil
		})
	})

	regCtx("evaluate_due_leaves", `evaluate_due_leaves() -> { ok: true }`, func(_ scriptenv.Ctx) scriptenv.Binding {
		return scriptenv.Func(func(c scriptenv.Ctx, _ ...any) (any, error) {
			fn, ok := c.App.GetItem[hr.EvaluateDueLeavesFunc]("hr", "services", "evaluate_due_leaves")
			if !ok || fn == nil {
				return nil, errors.New("hr.services.evaluate_due_leaves not available")
			}
			if err := fn(c.Context); err != nil {
				return nil, err
			}
			return map[string]any{"ok": true}, nil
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

	regCtx("approve_leave", `approve_leave({ id, approver_id? }) -> { approved: true, id }`, func(_ scriptenv.Ctx) scriptenv.Binding {
		return scriptenv.Func(func(c scriptenv.Ctx, args ...any) (any, error) {
			obj, err := requireObjectArg("approve_leave", args)
			if err != nil {
				return nil, err
			}
			id, ok := asInt64(obj["id"])
			if !ok || id <= 0 {
				return nil, errors.New("approve_leave requires a positive leave application id")
			}
			approverID, _ := asInt64(obj["approver_id"])
			if approverID <= 0 {
				approverID = currentUserID(c)
			}
			if approverID <= 0 {
				return nil, errors.New("approve_leave requires a positive approver_id")
			}
			fn, ok := c.App.GetItem[func(context.Context, int64, int64) error]("hr", "services", "approve_leave")
			if !ok || fn == nil {
				return nil, errors.New("hr.services.approve_leave not available")
			}
			if err := fn(c.Context, id, approverID); err != nil {
				return nil, err
			}
			return map[string]any{"approved": true, "id": id}, nil
		})
	})

	regCtx("revoke_leave_approval", `revoke_leave_approval({ id }) -> { revoked: true, id }`, func(_ scriptenv.Ctx) scriptenv.Binding {
		return scriptenv.Func(func(c scriptenv.Ctx, args ...any) (any, error) {
			id, err := parseIDArg("revoke_leave_approval", "leave application", args)
			if err != nil {
				return nil, err
			}
			fn, ok := c.App.GetItem[func(context.Context, int64) error]("hr", "services", "revoke_approval")
			if !ok || fn == nil {
				return nil, errors.New("hr.services.revoke_approval not available")
			}
			if err := fn(c.Context, id); err != nil {
				return nil, err
			}
			return map[string]any{"revoked": true, "id": id}, nil
		})
	})

	regCtx("reject_leave", `reject_leave({ id, rejected_by_id?, reason? }) -> { rejected: true, id }`, func(_ scriptenv.Ctx) scriptenv.Binding {
		return scriptenv.Func(func(c scriptenv.Ctx, args ...any) (any, error) {
			obj, err := requireObjectArg("reject_leave", args)
			if err != nil {
				return nil, err
			}
			id, ok := asInt64(obj["id"])
			if !ok || id <= 0 {
				return nil, errors.New("reject_leave requires a positive leave application id")
			}
			rejectedBy, _ := asInt64(obj["rejected_by_id"])
			if rejectedBy <= 0 {
				rejectedBy = currentUserID(c)
			}
			if rejectedBy <= 0 {
				return nil, errors.New("reject_leave requires a positive rejected_by_id")
			}
			var reason *string
			if r, ok := obj["reason"].(string); ok && strings.TrimSpace(r) != "" {
				trimmed := strings.TrimSpace(r)
				reason = &trimmed
			}
			fn, ok := c.App.GetItem[func(context.Context, int64, int64, *string) error]("hr", "services", "reject_leave")
			if !ok || fn == nil {
				return nil, errors.New("hr.services.reject_leave not available")
			}
			if err := fn(c.Context, id, rejectedBy, reason); err != nil {
				return nil, err
			}
			return map[string]any{"rejected": true, "id": id}, nil
		})
	})

	regCtx("revoke_leave_rejection", `revoke_leave_rejection({ id }) -> { revoked: true, id }`, func(_ scriptenv.Ctx) scriptenv.Binding {
		return scriptenv.Func(func(c scriptenv.Ctx, args ...any) (any, error) {
			id, err := parseIDArg("revoke_leave_rejection", "leave application", args)
			if err != nil {
				return nil, err
			}
			fn, ok := c.App.GetItem[func(context.Context, int64) error]("hr", "services", "revoke_rejection")
			if !ok || fn == nil {
				return nil, errors.New("hr.services.revoke_rejection not available")
			}
			if err := fn(c.Context, id); err != nil {
				return nil, err
			}
			return map[string]any{"revoked": true, "id": id}, nil
		})
	})

	regCtx("punch_in", `punch_in({ user_id?, latitude?, longitude? }) -> { id, user_id, started_at }`, func(_ scriptenv.Ctx) scriptenv.Binding {
		return scriptenv.Func(func(c scriptenv.Ctx, args ...any) (any, error) {
			uid := extractUserID(c, args)
			if uid <= 0 {
				return nil, errors.New("punch_in requires a positive user_id")
			}
			pt := extractLocation(args)
			fn, ok := c.App.GetItem[hr.PunchInFunc]("hr", "services", "punch_in")
			if !ok || fn == nil {
				return nil, errors.New("hr.services.punch_in not available")
			}
			att, err := fn(c.Context, uid, pt)
			if err != nil {
				return nil, err
			}
			return map[string]any{
				"id":         att.ID,
				"user_id":    att.UserID,
				"started_at": att.StartedAt.In(usersLib.Location(app, c.Context)).Format(time.RFC3339),
			}, nil
		})
	})

	regCtx("punch_out", `punch_out({ user_id?, latitude?, longitude? }) -> { id, user_id, started_at, ended_at }`, func(_ scriptenv.Ctx) scriptenv.Binding {
		return scriptenv.Func(func(c scriptenv.Ctx, args ...any) (any, error) {
			uid := extractUserID(c, args)
			if uid <= 0 {
				return nil, errors.New("punch_out requires a positive user_id")
			}
			pt := extractLocation(args)
			fn, ok := c.App.GetItem[hr.PunchOutFunc]("hr", "services", "punch_out")
			if !ok || fn == nil {
				return nil, errors.New("hr.services.punch_out not available")
			}
			att, err := fn(c.Context, uid, pt)
			if err != nil {
				return nil, err
			}
			var ended any
			if att.EndedAt != nil {
				ended = att.EndedAt.In(usersLib.Location(app, c.Context)).Format(time.RFC3339)
			}
			return map[string]any{
				"id":         att.ID,
				"user_id":    att.UserID,
				"started_at": att.StartedAt.In(usersLib.Location(app, c.Context)).Format(time.RFC3339),
				"ended_at":   ended,
			}, nil
		})
	})
}

func installHITLBindings(app *core.App) error {
	regHITL, ok := app.GetItem[scriptenv.RegisterHITLFunc]("script_env", "services", "register_hitl")
	if !ok || regHITL == nil {
		return nil
	}

	if err := regHITL(scriptenv.HITLBinding{
		Name:   "delete_employee",
		Doc:    "delete_employee({ id }) -> { deleted, id }  // requires human approval. Permanently deletes an employee record.",
		Format: employeeHITLFormatter("delete_employee", "Delete employee", "Permanently deletes this employee record."),
		Run: func(ctx context.Context, app *core.App, _ *int64, args []any) (any, error) {
			id, err := parseIDArg("delete_employee", "employee", args)
			if err != nil {
				return nil, err
			}
			fn, ok := app.GetItem[hr.DeleteEmployeeFunc]("hr", "services", "delete_employee")
			if !ok || fn == nil {
				return nil, errors.New("hr.services.delete_employee not available")
			}
			if err := fn(ctx, id); err != nil {
				return nil, err
			}
			return map[string]any{"deleted": true, "id": id}, nil
		},
	}); err != nil {
		return err
	}

	return regHITL(scriptenv.HITLBinding{
		Name:   "terminate_employee",
		Doc:    "terminate_employee({ id }) -> { terminated, id }  // requires human approval. Moves an employee to ex-employees.",
		Format: employeeHITLFormatter("terminate_employee", "Terminate employee", "Moves this employee to ex-employees."),
		Run: func(ctx context.Context, app *core.App, _ *int64, args []any) (any, error) {
			id, err := parseIDArg("terminate_employee", "employee", args)
			if err != nil {
				return nil, err
			}
			fn, ok := app.GetItem[hr.TerminateEmployeeFunc]("hr", "services", "terminate_employee")
			if !ok || fn == nil {
				return nil, errors.New("hr.services.terminate_employee not available")
			}
			if err := fn(ctx, id); err != nil {
				return nil, err
			}
			return map[string]any{"terminated": true, "id": id}, nil
		},
	})
}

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
		"present_address":            derefStr(e.PresentAddress),
		"present_pin_code":           derefStr(e.PresentPinCode),
		"permanent_address":          derefStr(e.PermanentAddress),
		"permanent_pin_code":         derefStr(e.PermanentPinCode),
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

func extractLocation(args []any) *hr.LocationPoint {
	if len(args) == 0 || args[0] == nil {
		return nil
	}
	obj, ok := args[0].(map[string]any)
	if !ok {
		return nil
	}
	lat, okLat := asFloat64(obj["latitude"])
	lon, okLon := asFloat64(obj["longitude"])
	if !okLat || !okLon {
		return nil
	}
	return &hr.LocationPoint{Latitude: lat, Longitude: lon}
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

// asInt64 converts Lua/Go numeric values to int64, truncating float64 values.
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
