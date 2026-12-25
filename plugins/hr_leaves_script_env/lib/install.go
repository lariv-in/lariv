package lib

import (
	"context"
	"errors"
	"fmt"
	"html"
	"io"
	"strings"
	"time"

	"github.com/a-h/templ"
	"github.com/lariv-in/lariv/core"
	hrleaves "github.com/lariv-in/lariv/plugins/hr_leaves/lib"
	scriptenv "github.com/lariv-in/lariv/plugins/script_env/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
)

// Install registers leave script_env bindings and HITL-gated delete/decision/journal/allocation tools.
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

	regCtx("get_leave_application", `get_leave_application({ id }) -> { id, applied_by_id, leave_type, start_date, end_date, day_part, working_days, reason, status, decided_by_id, decided_at, decision_reason } | nil`, func(_ scriptenv.Ctx) scriptenv.Binding {
		return scriptenv.Func(func(c scriptenv.Ctx, args ...any) (any, error) {
			id, err := parseIDArg("get_leave_application", "leave_application", args)
			if err != nil {
				return nil, err
			}
			fn, ok := c.App.GetItem[hrleaves.GetLeaveApplicationFunc]("hr_leaves", "services", "get_leave_application")
			if !ok || fn == nil {
				return nil, errors.New("hr_leaves.services.get_leave_application not available")
			}
			a, found, err := fn(c.Context, id)
			if err != nil || !found {
				return nil, err
			}
			return leaveAppMap(a, usersLib.Location(app, c.Context)), nil
		})
	})

	regCtx("search_leave_applications", `search_leave_applications({ applied_by_id?, leave_type?, status?, from?, to?, query?, limit? }) -> { results: [...] }`, func(_ scriptenv.Ctx) scriptenv.Binding {
		return scriptenv.Func(func(c scriptenv.Ctx, args ...any) (any, error) {
			var f hrleaves.LeaveApplicationFilter
			f.Limit = 20
			if len(args) > 0 && args[0] != nil {
				obj, err := requireObjectArg("search_leave_applications", args)
				if err != nil {
					return nil, err
				}
				f.AppliedByID, _ = asInt64(obj["applied_by_id"])
				f.LeaveType, _ = obj["leave_type"].(string)
				f.Status, _ = obj["status"].(string)
				f.Query, _ = obj["query"].(string)
				f.From, err = optDatePtr(obj, "from")
				if err != nil {
					return nil, err
				}
				f.To, err = optDatePtr(obj, "to")
				if err != nil {
					return nil, err
				}
				if l, ok := asInt64(obj["limit"]); ok && l > 0 {
					if l > 50 {
						l = 50
					}
					f.Limit = int(l)
				}
			}
			fn, ok := c.App.GetItem[hrleaves.SearchLeaveApplicationsFunc]("hr_leaves", "services", "search_leave_applications")
			if !ok || fn == nil {
				return nil, errors.New("hr_leaves.services.search_leave_applications not available")
			}
			rows, err := fn(c.Context, f)
			if err != nil {
				return nil, err
			}
			loc := usersLib.Location(app, c.Context)
			results := make([]map[string]any, 0, len(rows))
			for _, a := range rows {
				results = append(results, leaveAppMap(a, loc))
			}
			return map[string]any{"results": results}, nil
		})
	})

	regCtx("eligible_leave_types", `eligible_leave_types({ user_id?, start_date?, end_date?, day_part? }) -> { requested_days, types: [{ code, name, is_paid, allow_negative_balance, balance }] }`, func(_ scriptenv.Ctx) scriptenv.Binding {
		return scriptenv.Func(func(c scriptenv.Ctx, args ...any) (any, error) {
			uid := extractUserID(c, args)
			var sd, ed, dp string
			if len(args) > 0 && args[0] != nil {
				if obj, ok := args[0].(map[string]any); ok {
					sd, _ = obj["start_date"].(string)
					ed, _ = obj["end_date"].(string)
					dp, _ = obj["day_part"].(string)
				}
			}
			fn, ok := c.App.GetItem[hrleaves.EligibleLeaveTypesFunc]("hr_leaves", "services", "eligible_leave_types")
			if !ok || fn == nil {
				return nil, errors.New("hr_leaves.services.eligible_leave_types not available")
			}
			types, reqDays, err := fn(c.Context, uid, sd, ed, dp)
			if err != nil {
				return nil, err
			}
			out := make([]map[string]any, 0, len(types))
			for _, t := range types {
				out = append(out, map[string]any{
					"code":                   t.Code,
					"name":                   t.Name,
					"is_paid":                t.IsPaid,
					"allow_negative_balance": t.AllowNegativeBalance,
					"balance":                t.Balance,
				})
			}
			return map[string]any{"requested_days": reqDays, "types": out}, nil
		})
	})

	regCtx("create_leave_application", `create_leave_application({ applied_by_id?, leave_type, start_date, end_date?, day_part?, reason? }) -> { id, ... }`, func(_ scriptenv.Ctx) scriptenv.Binding {
		return scriptenv.Func(func(c scriptenv.Ctx, args ...any) (any, error) {
			obj, err := requireObjectArg("create_leave_application", args)
			if err != nil {
				return nil, err
			}
			in, err := parseLeaveAppWrite(c, obj, true)
			if err != nil {
				return nil, err
			}
			fn, ok := c.App.GetItem[hrleaves.CreateLeaveApplicationFunc]("hr_leaves", "services", "create_leave_application")
			if !ok || fn == nil {
				return nil, errors.New("hr_leaves.services.create_leave_application not available")
			}
			saved, err := fn(c.Context, in)
			if err != nil {
				return nil, err
			}
			return leaveAppMap(saved, usersLib.Location(app, c.Context)), nil
		})
	})

	regCtx("update_leave_application", `update_leave_application({ id, applied_by_id?, leave_type, start_date, end_date?, day_part?, reason? }) -> { id, ... }  // pending applications only`, func(_ scriptenv.Ctx) scriptenv.Binding {
		return scriptenv.Func(func(c scriptenv.Ctx, args ...any) (any, error) {
			obj, err := requireObjectArg("update_leave_application", args)
			if err != nil {
				return nil, err
			}
			id, ok := asInt64(obj["id"])
			if !ok || id <= 0 {
				return nil, errors.New("update_leave_application requires a positive id")
			}
			in, err := parseLeaveAppWrite(c, obj, false)
			if err != nil {
				return nil, err
			}
			fn, ok := c.App.GetItem[hrleaves.UpdateLeaveApplicationFunc]("hr_leaves", "services", "update_leave_application")
			if !ok || fn == nil {
				return nil, errors.New("hr_leaves.services.update_leave_application not available")
			}
			saved, err := fn(c.Context, id, in)
			if err != nil {
				return nil, err
			}
			return leaveAppMap(saved, usersLib.Location(app, c.Context)), nil
		})
	})

	regCtx("get_leave_journal_entry", `get_leave_journal_entry({ id }) -> { id, user_id, leave_type, application_id, datetime, amount, note } | nil`, func(_ scriptenv.Ctx) scriptenv.Binding {
		return scriptenv.Func(func(c scriptenv.Ctx, args ...any) (any, error) {
			id, err := parseIDArg("get_leave_journal_entry", "leave_journal", args)
			if err != nil {
				return nil, err
			}
			fn, ok := c.App.GetItem[hrleaves.GetLeaveJournalEntryFunc]("hr_leaves", "services", "get_leave_journal_entry")
			if !ok || fn == nil {
				return nil, errors.New("hr_leaves.services.get_leave_journal_entry not available")
			}
			j, found, err := fn(c.Context, id)
			if err != nil || !found {
				return nil, err
			}
			return journalMap(j, usersLib.Location(app, c.Context)), nil
		})
	})

	regCtx("search_leave_journal", `search_leave_journal({ user_id?, leave_type?, query?, limit? }) -> { results: [...] }`, func(_ scriptenv.Ctx) scriptenv.Binding {
		return scriptenv.Func(func(c scriptenv.Ctx, args ...any) (any, error) {
			var f hrleaves.LeaveJournalFilter
			f.Limit = 20
			if len(args) > 0 && args[0] != nil {
				obj, err := requireObjectArg("search_leave_journal", args)
				if err != nil {
					return nil, err
				}
				f.UserID, _ = asInt64(obj["user_id"])
				f.LeaveType, _ = obj["leave_type"].(string)
				f.Query, _ = obj["query"].(string)
				if l, ok := asInt64(obj["limit"]); ok && l > 0 {
					if l > 50 {
						l = 50
					}
					f.Limit = int(l)
				}
			}
			fn, ok := c.App.GetItem[hrleaves.SearchLeaveJournalFunc]("hr_leaves", "services", "search_leave_journal")
			if !ok || fn == nil {
				return nil, errors.New("hr_leaves.services.search_leave_journal not available")
			}
			rows, err := fn(c.Context, f)
			if err != nil {
				return nil, err
			}
			loc := usersLib.Location(app, c.Context)
			results := make([]map[string]any, 0, len(rows))
			for _, j := range rows {
				results = append(results, journalMap(j, loc))
			}
			return map[string]any{"results": results}, nil
		})
	})

	regCtx("leave_journal_balances", `leave_journal_balances({ user_id? }) -> { <code: balance> }`, func(_ scriptenv.Ctx) scriptenv.Binding {
		return scriptenv.Func(func(c scriptenv.Ctx, args ...any) (any, error) {
			uid := extractUserID(c, args)
			if uid <= 0 {
				return nil, errors.New("leave_journal_balances requires a positive user_id")
			}
			fn, ok := c.App.GetItem[hrleaves.LeaveBalancesFunc]("hr_leaves", "services", "leave_balances")
			if !ok || fn == nil {
				return nil, errors.New("hr_leaves.services.leave_balances not available")
			}
			bals, err := fn(c.Context, uid)
			if err != nil {
				return nil, err
			}
			out := make(map[string]any, len(bals))
			for _, b := range bals {
				out[b.Code] = b.Balance
			}
			return out, nil
		})
	})

	regCtx("unpaid_leave_days", `unpaid_leave_days({ user_id?, from?, to? }) -> { days }`, func(_ scriptenv.Ctx) scriptenv.Binding {
		return scriptenv.Func(func(c scriptenv.Ctx, args ...any) (any, error) {
			uid := extractUserID(c, args)
			if uid <= 0 {
				return nil, errors.New("unpaid_leave_days requires a positive user_id")
			}
			var from, to time.Time
			if len(args) > 0 && args[0] != nil {
				if obj, ok := args[0].(map[string]any); ok {
					if f, err := optDatePtr(obj, "from"); err != nil {
						return nil, err
					} else if f != nil {
						from = *f
					}
					if t, err := optDatePtr(obj, "to"); err != nil {
						return nil, err
					} else if t != nil {
						to = *t
					}
				}
			}
			fn, ok := c.App.GetItem[hrleaves.UnpaidLeaveDaysFunc]("hr_leaves", "services", "unpaid_leave_days")
			if !ok || fn == nil {
				return nil, errors.New("hr_leaves.services.unpaid_leave_days not available")
			}
			days, err := fn(c.Context, uid, from, to)
			if err != nil {
				return nil, err
			}
			return map[string]any{"days": days}, nil
		})
	})

	regCtx("get_employee_leave_allocation", `get_employee_leave_allocation({ user_id, leave_type }) -> { user_id, leave_type, enabled, accrual_amount, schedule_kind, schedule_month, schedule_day, consecutive_required, max_balance } | nil`, func(_ scriptenv.Ctx) scriptenv.Binding {
		return scriptenv.Func(func(c scriptenv.Ctx, args ...any) (any, error) {
			obj, err := requireObjectArg("get_employee_leave_allocation", args)
			if err != nil {
				return nil, err
			}
			uid, ok := asInt64(obj["user_id"])
			lt, _ := obj["leave_type"].(string)
			if !ok || uid <= 0 || strings.TrimSpace(lt) == "" {
				return nil, errors.New("get_employee_leave_allocation requires user_id and leave_type")
			}
			fn, ok := c.App.GetItem[hrleaves.GetEmployeeLeaveAllocationFunc]("hr_leaves", "services", "get_employee_leave_allocation")
			if !ok || fn == nil {
				return nil, errors.New("hr_leaves.services.get_employee_leave_allocation not available")
			}
			a, found, err := fn(c.Context, uid, lt)
			if err != nil || !found {
				return nil, err
			}
			return allocMap(a), nil
		})
	})

	regCtx("search_employee_leave_allocations", `search_employee_leave_allocations({ user_id?, leave_type?, limit? }) -> { results: [...] }`, func(_ scriptenv.Ctx) scriptenv.Binding {
		return scriptenv.Func(func(c scriptenv.Ctx, args ...any) (any, error) {
			var uid int64
			var lt string
			limit := 20
			if len(args) > 0 && args[0] != nil {
				if obj, ok := args[0].(map[string]any); ok {
					uid, _ = asInt64(obj["user_id"])
					lt, _ = obj["leave_type"].(string)
					if l, ok := asInt64(obj["limit"]); ok && l > 0 {
						if l > 50 {
							l = 50
						}
						limit = int(l)
					}
				}
			}
			fn, ok := c.App.GetItem[hrleaves.SearchEmployeeLeaveAllocationsFunc]("hr_leaves", "services", "search_employee_leave_allocations")
			if !ok || fn == nil {
				return nil, errors.New("hr_leaves.services.search_employee_leave_allocations not available")
			}
			rows, err := fn(c.Context, uid, lt, limit)
			if err != nil {
				return nil, err
			}
			results := make([]map[string]any, 0, len(rows))
			for _, a := range rows {
				results = append(results, allocMap(a))
			}
			return map[string]any{"results": results}, nil
		})
	})
}

func installHITLBindings(app *core.App) error {
	regHITL, ok := app.GetItem[scriptenv.RegisterHITLFunc]("script_env", "services", "register_hitl")
	if !ok || regHITL == nil {
		return nil
	}
	revokeFn := func(name string) scriptenv.HITLBinding {
		return scriptenv.HITLBinding{
			Name: name,
			Doc:  name + "({ id }) -> { revoked, id }  // reverts leave application to pending and removes journal debits; requires human approval",
			Format: leaveAppCard(name, "Revoke leave decision", "Reverts leave application to pending and removes any journal debit."),
			Run: func(ctx context.Context, a *core.App, _ *int64, args []any) (any, error) {
				id, err := parseIDArg(name, "leave_application", args)
				if err != nil {
					return nil, err
				}
				fn, ok := a.GetItem[hrleaves.RevokeLeaveDecisionFunc]("hr_leaves", "services", "revoke_leave_decision")
				if !ok || fn == nil {
					return nil, errors.New("hr_leaves.services.revoke_leave_decision not available")
				}
				if err := fn(ctx, id); err != nil {
					return nil, err
				}
				return map[string]any{"revoked": true, "id": id}, nil
			},
		}
	}

	bindings := []scriptenv.HITLBinding{
		{
			Name:   "delete_leave_application",
			Doc:    "delete_leave_application({ id }) -> { deleted, id }  // pending only; requires human approval",
			Format: leaveAppCard("delete_leave_application", "Delete leave application", "Permanently deletes this pending leave application."),
			Run: func(ctx context.Context, a *core.App, _ *int64, args []any) (any, error) {
				id, err := parseIDArg("delete_leave_application", "leave_application", args)
				if err != nil {
					return nil, err
				}
				fn, ok := a.GetItem[hrleaves.DeleteLeaveApplicationFunc]("hr_leaves", "services", "delete_leave_application")
				if !ok || fn == nil {
					return nil, errors.New("hr_leaves.services.delete_leave_application not available")
				}
				if err := fn(ctx, id); err != nil {
					return nil, err
				}
				return map[string]any{"deleted": true, "id": id}, nil
			},
		},
		{
			Name:   "approve_leave",
			Doc:    "approve_leave({ id, approver_id? }) -> { approved, id }  // debits leave journal; requires human approval",
			Format: leaveAppCard("approve_leave", "Approve leave application", "Approves leave and debits employee leave balance."),
			Run: func(ctx context.Context, a *core.App, _ *int64, args []any) (any, error) {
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
					approverID = currentUserIDFromApp(a, ctx)
				}
				if approverID <= 0 {
					return nil, errors.New("approve_leave requires a positive approver_id")
				}
				fn, ok := a.GetItem[hrleaves.ApproveLeaveFunc]("hr_leaves", "services", "approve_leave")
				if !ok || fn == nil {
					return nil, errors.New("hr_leaves.services.approve_leave not available")
				}
				if err := fn(ctx, id, approverID); err != nil {
					return nil, err
				}
				return map[string]any{"approved": true, "id": id}, nil
			},
		},
		{
			Name:   "reject_leave",
			Doc:    "reject_leave({ id, rejected_by_id?, reason? }) -> { rejected, id }  // requires human approval",
			Format: leaveAppCard("reject_leave", "Reject leave application", "Rejects this pending leave application."),
			Run: func(ctx context.Context, a *core.App, _ *int64, args []any) (any, error) {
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
					rejectedBy = currentUserIDFromApp(a, ctx)
				}
				if rejectedBy <= 0 {
					return nil, errors.New("reject_leave requires a positive rejected_by_id")
				}
				var reason *string
				if r, ok := obj["reason"].(string); ok && strings.TrimSpace(r) != "" {
					t := strings.TrimSpace(r)
					reason = &t
				}
				fn, ok := a.GetItem[hrleaves.RejectLeaveFunc]("hr_leaves", "services", "reject_leave")
				if !ok || fn == nil {
					return nil, errors.New("hr_leaves.services.reject_leave not available")
				}
				if err := fn(ctx, id, rejectedBy, reason); err != nil {
					return nil, err
				}
				return map[string]any{"rejected": true, "id": id}, nil
			},
		},
		revokeFn("revoke_leave_decision"),
		revokeFn("revoke_leave_approval"),
		revokeFn("revoke_leave_rejection"),
		{
			Name: "credit_leave_journal",
			Doc:  "credit_leave_journal({ user_id, leave_type, amount, note? }) -> { id }  // adjusts employee leave balance; requires human approval",
			Format: func(_ context.Context, _ *core.App, args []any) (templ.Component, error) {
				obj, err := requireObjectArg("credit_leave_journal", args)
				if err != nil {
					return nil, err
				}
				return card("Credit leave journal", "", [][2]string{
					{"User ID", fmt.Sprintf("%v", obj["user_id"])},
					{"Leave type", fmt.Sprintf("%v", obj["leave_type"])},
					{"Amount", fmt.Sprintf("%v", obj["amount"])},
					{"Note", fmt.Sprintf("%v", obj["note"])},
				}, false), nil
			},
			Run: func(ctx context.Context, a *core.App, _ *int64, args []any) (any, error) {
				obj, err := requireObjectArg("credit_leave_journal", args)
				if err != nil {
					return nil, err
				}
				uid, ok := asInt64(obj["user_id"])
				lt, _ := obj["leave_type"].(string)
				amt, okAmt := asFloat64(obj["amount"])
				note, _ := obj["note"].(string)
				if !ok || uid <= 0 || strings.TrimSpace(lt) == "" || !okAmt {
					return nil, errors.New("credit_leave_journal requires user_id, leave_type, and numeric amount")
				}
				fn, ok := a.GetItem[hrleaves.CreditJournalFunc]("hr_leaves", "services", "credit_journal")
				if !ok || fn == nil {
					return nil, errors.New("hr_leaves.services.credit_journal not available")
				}
				id, err := fn(ctx, uid, strings.TrimSpace(lt), amt, strings.TrimSpace(note))
				if err != nil {
					return nil, err
				}
				return map[string]any{"id": id}, nil
			},
		},
		{
			Name: "update_leave_journal_entry",
			Doc:  "update_leave_journal_entry({ id, leave_type, amount, note?, datetime? }) -> { id, ... }  // requires human approval",
			Format: func(_ context.Context, _ *core.App, args []any) (templ.Component, error) {
				obj, err := requireObjectArg("update_leave_journal_entry", args)
				if err != nil {
					return nil, err
				}
				return card("Update leave journal entry", "", [][2]string{
					{"Journal ID", fmt.Sprintf("%v", obj["id"])},
					{"Leave type", fmt.Sprintf("%v", obj["leave_type"])},
					{"Amount", fmt.Sprintf("%v", obj["amount"])},
					{"Note", fmt.Sprintf("%v", obj["note"])},
				}, false), nil
			},
			Run: func(ctx context.Context, a *core.App, _ *int64, args []any) (any, error) {
				obj, err := requireObjectArg("update_leave_journal_entry", args)
				if err != nil {
					return nil, err
				}
				id, ok := asInt64(obj["id"])
				lt, _ := obj["leave_type"].(string)
				amt, okAmt := asFloat64(obj["amount"])
				note, _ := obj["note"].(string)
				if !ok || id <= 0 || strings.TrimSpace(lt) == "" || !okAmt {
					return nil, errors.New("update_leave_journal_entry requires id, leave_type, and numeric amount")
				}
				dt, err := optTimePtr(obj, "datetime")
				if err != nil {
					return nil, err
				}
				fn, ok := a.GetItem[hrleaves.UpdateLeaveJournalEntryFunc]("hr_leaves", "services", "update_leave_journal_entry")
				if !ok || fn == nil {
					return nil, errors.New("hr_leaves.services.update_leave_journal_entry not available")
				}
				j, err := fn(ctx, id, hrleaves.LeaveJournalUpdate{LeaveType: lt, Amount: amt, Note: note, Datetime: dt})
				if err != nil {
					return nil, err
				}
				return journalMap(j, usersLib.Location(a, ctx)), nil
			},
		},
		{
			Name: "delete_leave_journal_entry",
			Doc:  "delete_leave_journal_entry({ id }) -> { deleted, id }  // requires human approval",
			Format: func(ctx context.Context, a *core.App, args []any) (templ.Component, error) {
				id, err := parseIDArg("delete_leave_journal_entry", "leave_journal", args)
				if err != nil {
					return nil, err
				}
				rows := [][2]string{{"Journal ID", fmt.Sprintf("#%d", id)}}
				if fn, ok := a.GetItem[hrleaves.GetLeaveJournalEntryFunc]("hr_leaves", "services", "get_leave_journal_entry"); ok && fn != nil {
					if j, found, err := fn(ctx, id); err == nil && found {
						rows = append(rows,
							[2]string{"User ID", fmt.Sprintf("#%d", j.UserID)},
							[2]string{"Leave type", j.LeaveType},
							[2]string{"Amount", fmt.Sprintf("%g", j.Amount)},
							[2]string{"Note", j.Note},
						)
					}
				}
				return card("Delete leave journal entry", "Changes employee leave balance immediately.", rows, true), nil
			},
			Run: func(ctx context.Context, a *core.App, _ *int64, args []any) (any, error) {
				id, err := parseIDArg("delete_leave_journal_entry", "leave_journal", args)
				if err != nil {
					return nil, err
				}
				fn, ok := a.GetItem[hrleaves.DeleteJournalEntryFunc]("hr_leaves", "services", "delete_journal_entry")
				if !ok || fn == nil {
					return nil, errors.New("hr_leaves.services.delete_journal_entry not available")
				}
				if err := fn(ctx, id); err != nil {
					return nil, err
				}
				return map[string]any{"deleted": true, "id": id}, nil
			},
		},
		{
			Name: "recalculate_leave_journal",
			Doc:  "recalculate_leave_journal({ user_id? }) -> { recalculated: true }  // rebuilds auto-accrued entries; requires human approval",
			Format: func(_ context.Context, _ *core.App, args []any) (templ.Component, error) {
				scope := "ALL employees"
				if len(args) > 0 && args[0] != nil {
					if obj, ok := args[0].(map[string]any); ok {
						if uid, ok := asInt64(obj["user_id"]); ok && uid > 0 {
							scope = fmt.Sprintf("User #%d", uid)
						}
					}
				}
				return card("Recalculate leave journal", "Deletes and regenerates auto-accrued journal rows.", [][2]string{{"Scope", scope}}, true), nil
			},
			Run: func(ctx context.Context, a *core.App, _ *int64, args []any) (any, error) {
				var target *int64
				if len(args) > 0 && args[0] != nil {
					if obj, ok := args[0].(map[string]any); ok {
						if uid, ok := asInt64(obj["user_id"]); ok && uid > 0 {
							target = &uid
						}
					}
				}
				fn, ok := a.GetItem[hrleaves.RecalculateLeaveJournalFunc]("hr_leaves", "services", "recalculate_leave_journal")
				if !ok || fn == nil {
					return nil, errors.New("hr_leaves.services.recalculate_leave_journal not available")
				}
				if err := fn(ctx, target); err != nil {
					return nil, err
				}
				return map[string]any{"recalculated": true}, nil
			},
		},
		{
			Name: "upsert_employee_leave_allocation",
			Doc:  "upsert_employee_leave_allocation({ user_id, leave_type, enabled?, accrual_amount?, schedule_kind?, schedule_month?, schedule_day?, consecutive_required?, max_balance? }) -> { saved: true }  // requires human approval",
			Format: func(_ context.Context, _ *core.App, args []any) (templ.Component, error) {
				obj, err := requireObjectArg("upsert_employee_leave_allocation", args)
				if err != nil {
					return nil, err
				}
				return card("Save employee leave allocation", "", [][2]string{
					{"User ID", fmt.Sprintf("%v", obj["user_id"])},
					{"Leave type", fmt.Sprintf("%v", obj["leave_type"])},
				}, false), nil
			},
			Run: func(ctx context.Context, a *core.App, _ *int64, args []any) (any, error) {
				obj, err := requireObjectArg("upsert_employee_leave_allocation", args)
				if err != nil {
					return nil, err
				}
				uid, ok := asInt64(obj["user_id"])
				lt, _ := obj["leave_type"].(string)
				if !ok || uid <= 0 || strings.TrimSpace(lt) == "" {
					return nil, errors.New("upsert_employee_leave_allocation requires user_id and leave_type")
				}
				alloc := hrleaves.EmployeeLeaveAllocation{UserID: uid, LeaveType: strings.TrimSpace(lt)}
				if b, ok := obj["enabled"].(bool); ok {
					alloc.Enabled = &b
				}
				if f, ok := asFloat64(obj["accrual_amount"]); ok {
					alloc.AccrualAmount = &f
				}
				if s, ok := obj["schedule_kind"].(string); ok {
					alloc.ScheduleKind = &s
				}
				if n, ok := asInt64(obj["schedule_month"]); ok {
					mi := int(n)
					alloc.ScheduleMonth = &mi
				}
				if s, ok := obj["schedule_day"].(string); ok {
					alloc.ScheduleDay = &s
				}
				if n, ok := asInt64(obj["consecutive_required"]); ok {
					alloc.ConsecutiveRequired = &n
				}
				if f, ok := asFloat64(obj["max_balance"]); ok {
					alloc.MaxBalance = &f
				}
				fn, ok := a.GetItem[hrleaves.SaveEmployeeLeaveAllocationFunc]("hr_leaves", "services", "save_employee_leave_allocation")
				if !ok || fn == nil {
					return nil, errors.New("hr_leaves.services.save_employee_leave_allocation not available")
				}
				if err := fn(ctx, alloc); err != nil {
					return nil, err
				}
				return map[string]any{"saved": true, "user_id": uid, "leave_type": alloc.LeaveType}, nil
			},
		},
		{
			Name: "delete_employee_leave_allocation",
			Doc:  "delete_employee_leave_allocation({ user_id, leave_type }) -> { deleted, user_id, leave_type }  // requires human approval",
			Format: func(_ context.Context, _ *core.App, args []any) (templ.Component, error) {
				obj, err := requireObjectArg("delete_employee_leave_allocation", args)
				if err != nil {
					return nil, err
				}
				return card("Delete employee leave allocation", "Employee will fall back to global leave accrual defaults.", [][2]string{
					{"User ID", fmt.Sprintf("%v", obj["user_id"])},
					{"Leave type", fmt.Sprintf("%v", obj["leave_type"])},
				}, true), nil
			},
			Run: func(ctx context.Context, a *core.App, _ *int64, args []any) (any, error) {
				obj, err := requireObjectArg("delete_employee_leave_allocation", args)
				if err != nil {
					return nil, err
				}
				uid, ok := asInt64(obj["user_id"])
				lt, _ := obj["leave_type"].(string)
				if !ok || uid <= 0 || strings.TrimSpace(lt) == "" {
					return nil, errors.New("delete_employee_leave_allocation requires user_id and leave_type")
				}
				fn, ok := a.GetItem[hrleaves.DeleteEmployeeLeaveAllocationFunc]("hr_leaves", "services", "delete_employee_leave_allocation")
				if !ok || fn == nil {
					return nil, errors.New("hr_leaves.services.delete_employee_leave_allocation not available")
				}
				if err := fn(ctx, uid, lt); err != nil {
					return nil, err
				}
				return map[string]any{"deleted": true, "user_id": uid, "leave_type": strings.TrimSpace(lt)}, nil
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

func leaveAppCard(name, title, warning string) func(context.Context, *core.App, []any) (templ.Component, error) {
	return func(ctx context.Context, a *core.App, args []any) (templ.Component, error) {
		id, err := parseIDArg(name, "leave_application", args)
		if err != nil {
			return nil, err
		}
		rows := [][2]string{{"Application ID", fmt.Sprintf("#%d", id)}}
		if fn, ok := a.GetItem[hrleaves.GetLeaveApplicationFunc]("hr_leaves", "services", "get_leave_application"); ok && fn != nil {
			if la, found, err := fn(ctx, id); err == nil && found {
				rows = append(rows,
					[2]string{"User ID", fmt.Sprintf("#%d", la.AppliedByID)},
					[2]string{"Type", la.LeaveType},
					[2]string{"Dates", fmt.Sprintf("%s to %s", la.StartDate.Format("2006-01-02"), la.EndDate.Format("2006-01-02"))},
					[2]string{"Working days", fmt.Sprintf("%g", la.WorkingDays)},
					[2]string{"Status", la.Status},
				)
			}
		}
		return card(title, warning, rows, strings.HasPrefix(name, "delete_") || strings.HasPrefix(name, "reject_") || strings.HasPrefix(name, "revoke_")), nil
	}
}

func card(title, warning string, rows [][2]string, danger bool) templ.Component {
	color := ""
	if danger {
		color = `color:var(--lariv-error,#ef4444);`
	}
	var b strings.Builder
	fmt.Fprintf(&b, `<div style="display:flex;flex-direction:column;gap:0.25rem;font-size:0.75rem;"><div style="font-weight:600;%s">%s</div>`, color, html.EscapeString(title))
	if warning != "" {
		fmt.Fprintf(&b, `<div style="opacity:0.85;">%s</div>`, html.EscapeString(warning))
	}
	for _, r := range rows {
		if r[1] == "" {
			continue
		}
		fmt.Fprintf(&b, `<div><span style="opacity:0.7;">%s: </span><span>%s</span></div>`, html.EscapeString(r[0]), html.EscapeString(r[1]))
	}
	b.WriteString(`</div>`)
	content := b.String()
	return templ.ComponentFunc(func(_ context.Context, w io.Writer) error {
		_, err := io.WriteString(w, content)
		return err
	})
}

func parseLeaveAppWrite(c scriptenv.Ctx, obj map[string]any, isCreate bool) (hrleaves.LeaveApplicationWrite, error) {
	uid, _ := asInt64(obj["applied_by_id"])
	if uid <= 0 && isCreate {
		uid = currentUserIDFromApp(c.App, c.Context)
	}
	if isCreate && uid <= 0 {
		return hrleaves.LeaveApplicationWrite{}, errors.New("applied_by_id is required")
	}
	lt, _ := obj["leave_type"].(string)
	if strings.TrimSpace(lt) == "" {
		return hrleaves.LeaveApplicationWrite{}, errors.New("leave_type is required")
	}
	sd, err := optDatePtr(obj, "start_date")
	if err != nil || sd == nil {
		return hrleaves.LeaveApplicationWrite{}, errors.New("start_date must be YYYY-MM-DD")
	}
	ed, err := optDatePtr(obj, "end_date")
	if err != nil {
		return hrleaves.LeaveApplicationWrite{}, err
	}
	endDate := *sd
	if ed != nil {
		endDate = *ed
	}
	dp, _ := obj["day_part"].(string)
	reason, _ := obj["reason"].(string)
	return hrleaves.LeaveApplicationWrite{
		AppliedByID: uid, LeaveType: strings.TrimSpace(lt),
		StartDate: *sd, EndDate: endDate, DayPart: strings.TrimSpace(dp), Reason: strings.TrimSpace(reason),
	}, nil
}

func leaveAppMap(a hrleaves.LeaveApplication, loc *time.Location) map[string]any {
	var decBy, decAt, decReason any
	if a.DecidedByID != nil {
		decBy = *a.DecidedByID
	}
	if a.DecidedAt != nil {
		decAt = a.DecidedAt.In(loc).Format(time.RFC3339)
	}
	if a.DecisionReason != nil {
		decReason = *a.DecisionReason
	}
	return map[string]any{
		"id":              a.ID,
		"applied_by_id":   a.AppliedByID,
		"leave_type":      a.LeaveType,
		"start_date":      a.StartDate.Format("2006-01-02"),
		"end_date":        a.EndDate.Format("2006-01-02"),
		"day_part":        a.DayPart,
		"working_days":    a.WorkingDays,
		"reason":          a.Reason,
		"status":          a.Status,
		"decided_by_id":   decBy,
		"decided_at":      decAt,
		"decision_reason": decReason,
	}
}

func journalMap(j hrleaves.LeaveJournalEntry, loc *time.Location) map[string]any {
	var appID any
	if j.ApplicationID != nil {
		appID = *j.ApplicationID
	}
	return map[string]any{
		"id":             j.ID,
		"user_id":        j.UserID,
		"leave_type":     j.LeaveType,
		"application_id": appID,
		"datetime":       j.Datetime.In(loc).Format(time.RFC3339),
		"amount":         j.Amount,
		"note":           j.Note,
	}
}

func allocMap(a hrleaves.EmployeeLeaveAllocation) map[string]any {
	return map[string]any{
		"user_id":              a.UserID,
		"leave_type":           a.LeaveType,
		"enabled":              a.Enabled,
		"accrual_amount":       a.AccrualAmount,
		"schedule_kind":        a.ScheduleKind,
		"schedule_month":       a.ScheduleMonth,
		"schedule_day":         a.ScheduleDay,
		"consecutive_required": a.ConsecutiveRequired,
		"max_balance":          a.MaxBalance,
	}
}

func currentUserIDFromApp(app *core.App, ctx context.Context) int64 {
	if fn, ok := app.GetItem[func(context.Context) (int64, string, bool, bool)]("users", "current_user"); ok && fn != nil {
		if uid, _, _, ok := fn(ctx); ok && uid > 0 {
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
	return currentUserIDFromApp(c.App, c.Context)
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

func optDatePtr(obj map[string]any, key string) (*time.Time, error) {
	v, exists := obj[key]
	if !exists || v == nil {
		return nil, nil
	}
	s, ok := v.(string)
	if !ok || strings.TrimSpace(s) == "" {
		return nil, nil
	}
	t, err := time.Parse("2006-01-02", strings.TrimSpace(s))
	if err != nil {
		return nil, fmt.Errorf("%s must be YYYY-MM-DD", key)
	}
	u := t.UTC()
	return &u, nil
}

func optTimePtr(obj map[string]any, key string) (*time.Time, error) {
	v, exists := obj[key]
	if !exists || v == nil {
		return nil, nil
	}
	s, ok := v.(string)
	if !ok || strings.TrimSpace(s) == "" {
		return nil, nil
	}
	for _, layout := range []string{time.RFC3339, "2006-01-02T15:04:05", "2006-01-02T15:04", "2006-01-02"} {
		if t, err := time.Parse(layout, strings.TrimSpace(s)); err == nil {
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
