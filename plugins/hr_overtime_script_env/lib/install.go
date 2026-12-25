package lib

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"strings"
	"time"

	"github.com/a-h/templ"
	"github.com/lariv-in/lariv/core"
	hrot "github.com/lariv-in/lariv/plugins/hr_overtime/lib"
	scriptenv "github.com/lariv-in/lariv/plugins/script_env/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
)

// Install registers overtime script_env bindings and HITL-gated mutations/decisions.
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

	regCtx("get_overtime_entry", `get_overtime_entry({ id }) -> { id, user_id, work_date, day_type, worked_duration, expected_duration, overtime_duration, undertime_duration, multiplier, weighted_overtime, proposed_co, approved_co, status, decided_by_id, decided_at, decision_note, journal_entry_id } | nil`, func(_ scriptenv.Ctx) scriptenv.Binding {
		return scriptenv.Func(func(c scriptenv.Ctx, args ...any) (any, error) {
			id, err := parseIDArg("get_overtime_entry", "overtime_entry", args)
			if err != nil {
				return nil, err
			}
			fn, ok := c.App.GetItem[hrot.GetOvertimeEntryFunc]("hr_overtime", "services", "get_overtime_entry")
			if !ok || fn == nil {
				return nil, errors.New("hr_overtime.services.get_overtime_entry not available")
			}
			e, found, err := fn(c.Context, id)
			if err != nil || !found {
				return nil, err
			}
			return entryMap(e, usersLib.Location(app, c.Context)), nil
		})
	})

	regCtx("search_overtime_entries", `search_overtime_entries({ user_id?, status?, from?, to?, limit? }) -> { results: [...] }`, func(_ scriptenv.Ctx) scriptenv.Binding {
		return scriptenv.Func(func(c scriptenv.Ctx, args ...any) (any, error) {
			var f hrot.OvertimeEntryFilter
			f.Limit = 20
			if len(args) > 0 && args[0] != nil {
				obj, err := requireObjectArg("search_overtime_entries", args)
				if err != nil {
					return nil, err
				}
				f.UserID, _ = asInt64(obj["user_id"])
				f.Status, _ = obj["status"].(string)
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
			fn, ok := c.App.GetItem[hrot.SearchOvertimeEntriesFunc]("hr_overtime", "services", "search_overtime_entries")
			if !ok || fn == nil {
				return nil, errors.New("hr_overtime.services.search_overtime_entries not available")
			}
			rows, err := fn(c.Context, f)
			if err != nil {
				return nil, err
			}
			loc := usersLib.Location(app, c.Context)
			results := make([]map[string]any, 0, len(rows))
			for _, e := range rows {
				results = append(results, entryMap(e, loc))
			}
			return map[string]any{"results": results}, nil
		})
	})

	regCtx("overtime_payout_summaries", `overtime_payout_summaries({ user_id? }) -> { total_approved, total_pending, summaries: [...] }`, func(_ scriptenv.Ctx) scriptenv.Binding {
		return scriptenv.Func(func(c scriptenv.Ctx, args ...any) (any, error) {
			var uid int64
			if len(args) > 0 && args[0] != nil {
				if obj, ok := args[0].(map[string]any); ok {
					uid, _ = asInt64(obj["user_id"])
				}
			}
			fn, ok := c.App.GetItem[hrot.OvertimePayoutSummariesFunc]("hr_overtime", "services", "overtime_payout_summaries")
			if !ok || fn == nil {
				return nil, errors.New("hr_overtime.services.overtime_payout_summaries not available")
			}
			rows, totalApp, totalPend, err := fn(c.Context, uid)
			if err != nil {
				return nil, err
			}
			out := make([]map[string]any, 0, len(rows))
			for _, s := range rows {
				out = append(out, map[string]any{
					"user_id":           s.UserID,
					"employee_name":     s.EmployeeName,
					"base_salary":       s.BaseSalary,
					"hourly_rate":       s.HourlyRate,
					"approved_ot":       s.ApprovedOT.String(),
					"approved_payout":   s.ApprovedPayout,
					"pending_ot":        s.PendingOT.String(),
					"pending_payout":    s.PendingPayout,
					"unpaid_leave_days": s.UnpaidLeaveDays,
				})
			}
			return map[string]any{"total_approved": totalApp, "total_pending": totalPend, "summaries": out}, nil
		})
	})

	regCtx("scan_overtime_entries", `scan_overtime_entries() -> { upserted }`, func(_ scriptenv.Ctx) scriptenv.Binding {
		return scriptenv.Func(func(c scriptenv.Ctx, _ ...any) (any, error) {
			fn, ok := c.App.GetItem[hrot.ScanOvertimeEntriesFunc]("hr_overtime", "services", "scan_overtime_entries")
			if !ok || fn == nil {
				return nil, errors.New("hr_overtime.services.scan_overtime_entries not available")
			}
			n, err := fn(c.Context)
			if err != nil {
				return nil, err
			}
			return map[string]any{"upserted": n}, nil
		})
	})

	regCtx("get_overtime_preferences", `get_overtime_preferences() -> { minimum_overtime, overtime_debounce, co_hours_per_day, allow_half_co }`, func(_ scriptenv.Ctx) scriptenv.Binding {
		return scriptenv.Func(func(c scriptenv.Ctx, _ ...any) (any, error) {
			fn, ok := c.App.GetItem[hrot.GetOvertimePreferencesFunc]("hr_overtime", "services", "get_overtime_preferences")
			if !ok || fn == nil {
				return nil, errors.New("hr_overtime.services.get_overtime_preferences not available")
			}
			p, err := fn(c.Context)
			if err != nil {
				return nil, err
			}
			return prefsMap(p), nil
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
			Name: "create_overtime_entry",
			Doc:  "create_overtime_entry({ user_id, work_date, day_type?, worked_duration?, expected_duration?, overtime_duration?, undertime_duration?, multiplier?, proposed_co?, decision_note? }) -> { id, ... }  // requires human approval",
			Format: func(_ context.Context, _ *core.App, args []any) (templ.Component, error) {
				obj, err := requireObjectArg("create_overtime_entry", args)
				if err != nil {
					return nil, err
				}
				return card("Create overtime entry", "", [][2]string{
					{"User ID", fmt.Sprintf("%v", obj["user_id"])},
					{"Work date", fmt.Sprintf("%v", obj["work_date"])},
					{"Overtime", fmt.Sprintf("%v", obj["overtime_duration"])},
				}, false), nil
			},
			Run: func(ctx context.Context, a *core.App, _ *int64, args []any) (any, error) {
				obj, err := requireObjectArg("create_overtime_entry", args)
				if err != nil {
					return nil, err
				}
				in, err := parseEntryWrite(obj)
				if err != nil {
					return nil, err
				}
				fn, ok := a.GetItem[hrot.CreateOvertimeEntryFunc]("hr_overtime", "services", "create_overtime_entry")
				if !ok || fn == nil {
					return nil, errors.New("hr_overtime.services.create_overtime_entry not available")
				}
				saved, err := fn(ctx, in)
				if err != nil {
					return nil, err
				}
				return entryMap(saved, usersLib.Location(a, ctx)), nil
			},
		},
		{
			Name: "update_overtime_entry",
			Doc:  "update_overtime_entry({ id, user_id, work_date, day_type?, worked_duration?, expected_duration?, overtime_duration?, undertime_duration?, multiplier?, proposed_co?, decision_note? }) -> { id, ... }  // pending only; requires human approval",
			Format: func(_ context.Context, _ *core.App, args []any) (templ.Component, error) {
				obj, err := requireObjectArg("update_overtime_entry", args)
				if err != nil {
					return nil, err
				}
				return card("Update overtime entry", "", [][2]string{
					{"Entry ID", fmt.Sprintf("%v", obj["id"])},
					{"Work date", fmt.Sprintf("%v", obj["work_date"])},
					{"Overtime", fmt.Sprintf("%v", obj["overtime_duration"])},
				}, false), nil
			},
			Run: func(ctx context.Context, a *core.App, _ *int64, args []any) (any, error) {
				obj, err := requireObjectArg("update_overtime_entry", args)
				if err != nil {
					return nil, err
				}
				id, ok := asInt64(obj["id"])
				if !ok || id <= 0 {
					return nil, errors.New("update_overtime_entry requires a positive id")
				}
				in, err := parseEntryWrite(obj)
				if err != nil {
					return nil, err
				}
				fn, ok := a.GetItem[hrot.UpdateOvertimeEntryFunc]("hr_overtime", "services", "update_overtime_entry")
				if !ok || fn == nil {
					return nil, errors.New("hr_overtime.services.update_overtime_entry not available")
				}
				saved, err := fn(ctx, id, in)
				if err != nil {
					return nil, err
				}
				return entryMap(saved, usersLib.Location(a, ctx)), nil
			},
		},
		{
			Name:   "delete_overtime_entry",
			Doc:    "delete_overtime_entry({ id }) -> { deleted, id }  // non-approved only; requires human approval",
			Format: entryCard("delete_overtime_entry", "Delete overtime entry", "Permanently deletes this overtime entry.", true),
			Run: func(ctx context.Context, a *core.App, _ *int64, args []any) (any, error) {
				id, err := parseIDArg("delete_overtime_entry", "overtime_entry", args)
				if err != nil {
					return nil, err
				}
				fn, ok := a.GetItem[hrot.DeleteOvertimeEntryFunc]("hr_overtime", "services", "delete_overtime_entry")
				if !ok || fn == nil {
					return nil, errors.New("hr_overtime.services.delete_overtime_entry not available")
				}
				if err := fn(ctx, id); err != nil {
					return nil, err
				}
				return map[string]any{"deleted": true, "id": id}, nil
			},
		},
		{
			Name:   "approve_overtime_entry",
			Doc:    "approve_overtime_entry({ id, approver_id?, co_override?, note? }) -> { approved, id }  // credits CO leave; requires human approval",
			Format: entryCard("approve_overtime_entry", "Approve overtime entry", "Approves overtime and credits CO leave if > 0.", false),
			Run: func(ctx context.Context, a *core.App, _ *int64, args []any) (any, error) {
				obj, err := requireObjectArg("approve_overtime_entry", args)
				if err != nil {
					return nil, err
				}
				id, ok := asInt64(obj["id"])
				if !ok || id <= 0 {
					return nil, errors.New("approve_overtime_entry requires a positive id")
				}
				approverID, _ := asInt64(obj["approver_id"])
				if approverID <= 0 {
					approverID = currentUserIDFromApp(a, ctx)
				}
				if approverID <= 0 {
					return nil, errors.New("approve_overtime_entry requires a positive approver_id")
				}
				var coOverride *float64
				if v, ok := asFloat64(obj["co_override"]); ok {
					coOverride = &v
				}
				note, _ := obj["note"].(string)
				fn, ok := a.GetItem[hrot.ApproveOvertimeEntryFunc]("hr_overtime", "services", "approve_overtime_entry")
				if !ok || fn == nil {
					return nil, errors.New("hr_overtime.services.approve_overtime_entry not available")
				}
				if err := fn(ctx, id, approverID, coOverride, strings.TrimSpace(note)); err != nil {
					return nil, err
				}
				return map[string]any{"approved": true, "id": id}, nil
			},
		},
		{
			Name:   "reject_overtime_entry",
			Doc:    "reject_overtime_entry({ id, rejector_id?, note? }) -> { rejected, id }  // requires human approval",
			Format: entryCard("reject_overtime_entry", "Reject overtime entry", "Marks this pending overtime entry rejected.", true),
			Run: func(ctx context.Context, a *core.App, _ *int64, args []any) (any, error) {
				obj, err := requireObjectArg("reject_overtime_entry", args)
				if err != nil {
					return nil, err
				}
				id, ok := asInt64(obj["id"])
				if !ok || id <= 0 {
					return nil, errors.New("reject_overtime_entry requires a positive id")
				}
				rejectorID, _ := asInt64(obj["rejector_id"])
				if rejectorID <= 0 {
					rejectorID = currentUserIDFromApp(a, ctx)
				}
				if rejectorID <= 0 {
					return nil, errors.New("reject_overtime_entry requires a positive rejector_id")
				}
				note, _ := obj["note"].(string)
				fn, ok := a.GetItem[hrot.RejectOvertimeEntryFunc]("hr_overtime", "services", "reject_overtime_entry")
				if !ok || fn == nil {
					return nil, errors.New("hr_overtime.services.reject_overtime_entry not available")
				}
				if err := fn(ctx, id, rejectorID, strings.TrimSpace(note)); err != nil {
					return nil, err
				}
				return map[string]any{"rejected": true, "id": id}, nil
			},
		},
		{
			Name:   "revoke_overtime_entry",
			Doc:    "revoke_overtime_entry({ id }) -> { revoked, id }  // deletes linked CO journal entry and resets to pending; requires human approval",
			Format: entryCard("revoke_overtime_entry", "Revoke overtime decision", "Deletes linked CO leave credit and resets entry to pending.", true),
			Run: func(ctx context.Context, a *core.App, _ *int64, args []any) (any, error) {
				id, err := parseIDArg("revoke_overtime_entry", "overtime_entry", args)
				if err != nil {
					return nil, err
				}
				fn, ok := a.GetItem[hrot.RevokeOvertimeEntryFunc]("hr_overtime", "services", "revoke_overtime_entry")
				if !ok || fn == nil {
					return nil, errors.New("hr_overtime.services.revoke_overtime_entry not available")
				}
				if err := fn(ctx, id); err != nil {
					return nil, err
				}
				return map[string]any{"revoked": true, "id": id}, nil
			},
		},
		{
			Name: "update_overtime_preferences",
			Doc:  "update_overtime_preferences({ minimum_overtime?, overtime_debounce?, co_hours_per_day?, allow_half_co? }) -> { ... }  // partial update; requires human approval",
			Format: func(_ context.Context, _ *core.App, args []any) (templ.Component, error) {
				obj, err := requireObjectArg("update_overtime_preferences", args)
				if err != nil {
					return nil, err
				}
				b, _ := json.Marshal(obj)
				return card("Update overtime preferences", "", [][2]string{{"Changes", string(b)}}, false), nil
			},
			Run: func(ctx context.Context, a *core.App, _ *int64, args []any) (any, error) {
				obj, err := requireObjectArg("update_overtime_preferences", args)
				if err != nil {
					return nil, err
				}
				var patch hrot.OvertimePreferencesUpdate
				if raw, exists := obj["minimum_overtime"]; exists {
					patch.SetMinimumOvertime = true
					d, err := parseOptDurVal(raw, "minimum_overtime")
					if err != nil {
						return nil, err
					}
					patch.MinimumOvertime = d
				}
				if raw, exists := obj["overtime_debounce"]; exists {
					patch.SetOvertimeDebounce = true
					d, err := parseOptDurVal(raw, "overtime_debounce")
					if err != nil {
						return nil, err
					}
					patch.OvertimeDebounce = d
				}
				if raw, exists := obj["co_hours_per_day"]; exists {
					patch.SetCOHoursPerDay = true
					d, err := parseOptDurVal(raw, "co_hours_per_day")
					if err != nil {
						return nil, err
					}
					patch.COHoursPerDay = d
				}
				if raw, exists := obj["allow_half_co"]; exists {
					b, ok := raw.(bool)
					if !ok {
						return nil, errors.New("allow_half_co must be boolean")
					}
					patch.SetAllowHalfCO = true
					patch.AllowHalfCO = b
				}
				fn, ok := a.GetItem[hrot.UpdateOvertimePreferencesFunc]("hr_overtime", "services", "update_overtime_preferences")
				if !ok || fn == nil {
					return nil, errors.New("hr_overtime.services.update_overtime_preferences not available")
				}
				saved, err := fn(ctx, patch)
				if err != nil {
					return nil, err
				}
				return prefsMap(saved), nil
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

func entryCard(name, title, warning string, danger bool) func(context.Context, *core.App, []any) (templ.Component, error) {
	return func(ctx context.Context, a *core.App, args []any) (templ.Component, error) {
		id, err := parseIDArg(name, "overtime_entry", args)
		if err != nil {
			return nil, err
		}
		rows := [][2]string{{"Entry ID", fmt.Sprintf("#%d", id)}}
		if fn, ok := a.GetItem[hrot.GetOvertimeEntryFunc]("hr_overtime", "services", "get_overtime_entry"); ok && fn != nil {
			if e, found, err := fn(ctx, id); err == nil && found {
				rows = append(rows,
					[2]string{"User ID", fmt.Sprintf("#%d", e.UserID)},
					[2]string{"Work date", e.WorkDate.Format("2006-01-02")},
					[2]string{"Overtime", e.OvertimeDuration.String()},
					[2]string{"Status", e.Status},
				)
			}
		}
		return card(title, warning, rows, danger), nil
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

func parseEntryWrite(obj map[string]any) (hrot.OvertimeEntryWrite, error) {
	uid, ok := asInt64(obj["user_id"])
	if !ok || uid <= 0 {
		return hrot.OvertimeEntryWrite{}, errors.New("user_id must be a positive integer")
	}
	wd, err := optDatePtr(obj, "work_date")
	if err != nil || wd == nil {
		return hrot.OvertimeEntryWrite{}, errors.New("work_date must be YYYY-MM-DD")
	}
	dur := func(k string) (time.Duration, error) {
		d, err := parseOptDurVal(obj[k], k)
		if err != nil || d == nil {
			return 0, err
		}
		return *d, nil
	}
	wDur, err := dur("worked_duration")
	if err != nil {
		return hrot.OvertimeEntryWrite{}, err
	}
	eDur, err := dur("expected_duration")
	if err != nil {
		return hrot.OvertimeEntryWrite{}, err
	}
	otDur, err := dur("overtime_duration")
	if err != nil {
		return hrot.OvertimeEntryWrite{}, err
	}
	utDur, err := dur("undertime_duration")
	if err != nil {
		return hrot.OvertimeEntryWrite{}, err
	}
	mult, _ := asFloat64(obj["multiplier"])
	propCO, _ := asFloat64(obj["proposed_co"])
	dt, _ := obj["day_type"].(string)
	note, _ := obj["decision_note"].(string)
	return hrot.OvertimeEntryWrite{
		UserID: uid, WorkDate: *wd, DayType: dt,
		WorkedDuration: wDur, ExpectedDuration: eDur, OvertimeDuration: otDur, UndertimeDuration: utDur,
		Multiplier: mult, ProposedCO: propCO, DecisionNote: note,
	}, nil
}

func entryMap(e hrot.OvertimeEntry, loc *time.Location) map[string]any {
	var decBy, decAt, jID any
	if e.DecidedByID != nil {
		decBy = *e.DecidedByID
	}
	if e.DecidedAt != nil {
		decAt = e.DecidedAt.In(loc).Format(time.RFC3339)
	}
	if e.JournalEntryID != nil {
		jID = *e.JournalEntryID
	}
	return map[string]any{
		"id":                 e.ID,
		"user_id":            e.UserID,
		"work_date":          e.WorkDate.Format("2006-01-02"),
		"day_type":           e.DayType,
		"worked_duration":    e.WorkedDuration.String(),
		"expected_duration":  e.ExpectedDuration.String(),
		"overtime_duration":  e.OvertimeDuration.String(),
		"undertime_duration": e.UndertimeDuration.String(),
		"multiplier":         e.Multiplier,
		"weighted_overtime":  e.WeightedOvertime.String(),
		"proposed_co":        e.ProposedCO,
		"approved_co":        e.ApprovedCO,
		"status":             e.Status,
		"decided_by_id":      decBy,
		"decided_at":         decAt,
		"decision_note":      e.DecisionNote,
		"journal_entry_id":   jID,
	}
}

func prefsMap(p hrot.OvertimePreferences) map[string]any {
	durStr := func(d *time.Duration) any {
		if d == nil {
			return nil
		}
		return d.String()
	}
	return map[string]any{
		"minimum_overtime":  durStr(p.MinimumOvertime),
		"overtime_debounce": durStr(p.OvertimeDebounce),
		"co_hours_per_day":  durStr(p.COHoursPerDay),
		"allow_half_co":     p.AllowHalfCO,
	}
}

func parseOptDurVal(raw any, field string) (*time.Duration, error) {
	if raw == nil {
		return nil, nil
	}
	s, ok := raw.(string)
	if !ok {
		return nil, fmt.Errorf("%s must be a duration string (e.g. 2h, 15m) or null", field)
	}
	trimmed := strings.TrimSpace(s)
	if trimmed == "" {
		return nil, nil
	}
	d, err := time.ParseDuration(trimmed)
	if err != nil {
		return nil, fmt.Errorf("invalid %s: %w", field, err)
	}
	return &d, nil
}

func currentUserIDFromApp(app *core.App, ctx context.Context) int64 {
	if fn, ok := app.GetItem[func(context.Context) (int64, string, bool, bool)]("users", "current_user"); ok && fn != nil {
		if uid, _, _, ok := fn(ctx); ok && uid > 0 {
			return uid
		}
	}
	return 0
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
