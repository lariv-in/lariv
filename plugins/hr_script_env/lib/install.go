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
	llmassistant "github.com/lariv-in/lariv/plugins/llm_assistant/lib"
	scriptenv "github.com/lariv-in/lariv/plugins/script_env/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
)

// Install registers HR bindings in script_env and HITL-gated destructive bindings in llm_assistant.
func Install(app *core.App) error {
	if app == nil {
		return errors.New("app is nil")
	}
	installScriptBindings(app)
	installHITLBindings(app)
	return nil
}

func installScriptBindings(app *core.App) {
	regCtx, ok := app.GetItem[scriptenv.RegisterContextualFunc]("script_env", "services", "register_contextual")
	if !ok || regCtx == nil {
		return
	}

	regCtx("get_employee", `get_employee({ id }) -> { id, user_id, employee_code, manager_id, name, mobile, email, verified, profile_complete } | nil`, func(_ scriptenv.Ctx) scriptenv.Binding {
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
			return employeeMap(c.App, e), nil
		})
	})

	regCtx("employee_for_user", `employee_for_user({ user_id }) -> { id, user_id, employee_code, manager_id, name, mobile, email, verified, profile_complete } | nil`, func(_ scriptenv.Ctx) scriptenv.Binding {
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
			return employeeMap(c.App, e), nil
		})
	})

	regCtx("get_ex_employee", `get_ex_employee({ id }) -> { id, user_id, name, mobile, email, terminated_at } | nil`, func(_ scriptenv.Ctx) scriptenv.Binding {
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
			return map[string]any{
				"id":            x.ID,
				"user_id":       x.UserID,
				"name":          x.Name,
				"mobile":        string(x.Mobile),
				"email":         x.Email,
				"terminated_at": x.TerminatedAt.In(usersLib.Location(app, c.Context)).Format(time.RFC3339),
			}, nil
		})
	})

	regCtx("get_applicant", `get_applicant({ id }) -> { id, user_id, name, mobile, email, gender, job_form_id, remarks, address } | nil`, func(_ scriptenv.Ctx) scriptenv.Binding {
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
			return map[string]any{
				"id":          a.ID,
				"user_id":     a.UserID,
				"name":        a.Name,
				"mobile":      string(a.Mobile),
				"email":       a.Email,
				"gender":      derefStr(a.Gender),
				"job_form_id": derefInt64(a.JobFormID),
				"remarks":     derefStr(a.Remarks),
				"address":     derefStr(a.Address),
			}, nil
		})
	})

	regCtx("get_hr_preferences", `get_hr_preferences() -> { employee_id_format, attendance_range_meters, attendance_latitude, attendance_longitude }`, func(_ scriptenv.Ctx) scriptenv.Binding {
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

func installHITLBindings(app *core.App) {
	regHITL, ok := app.GetItem[llmassistant.RegisterHITLFunc]("llm_assistant", "services", "register_hitl")
	if !ok || regHITL == nil {
		return
	}

	regHITL(llmassistant.HITLBinding{
		Name: "delete_employee",
		Doc:  "delete_employee({ id }) -> { deleted, id }  // requires human approval. Permanently deletes an employee record.",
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
	})

	regHITL(llmassistant.HITLBinding{
		Name: "terminate_employee",
		Doc:  "terminate_employee({ id }) -> { terminated, id }  // requires human approval. Moves an employee to ex-employees.",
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

func employeeMap(app *core.App, e hr.Employee) map[string]any {
	complete := hr.EmployeeProfileComplete(e)
	if fn, ok := app.GetItem[hr.EmployeeProfileCompleteFunc]("hr", "services", "employee_profile_complete"); ok && fn != nil {
		complete = fn(e)
	}
	return map[string]any{
		"id":               e.ID,
		"user_id":          e.UserID,
		"employee_code":    e.EmployeeCode,
		"manager_id":       derefInt64(e.ManagerID),
		"name":             derefStr(e.Name),
		"mobile":           derefPhone(e.Mobile),
		"email":            derefStr(e.Email),
		"verified":         e.Verified,
		"profile_complete": complete,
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
