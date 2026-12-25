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
	hrhol "github.com/lariv-in/lariv/plugins/hr_holidays/lib"
	scriptenv "github.com/lariv-in/lariv/plugins/script_env/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
)

// Install registers work schedule, holiday, and off-block CRUD/resolution bindings
// and HITL-gated delete bindings in script_env.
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

	// --- Work schedules ---
	regCtx("get_work_schedule", `get_work_schedule({ id }) -> { id, name, is_default, timezone, weekly_off_days, work_start, work_end, expected_hours, auto_timeout, weekend_ot_multiplier, holiday_ot_multiplier } | nil`, func(_ scriptenv.Ctx) scriptenv.Binding {
		return scriptenv.Func(func(c scriptenv.Ctx, args ...any) (any, error) {
			id, err := parseIDArg("get_work_schedule", "work_schedule", args)
			if err != nil {
				return nil, err
			}
			fn, ok := c.App.GetItem[hrhol.GetWorkScheduleFunc]("hr_holidays", "services", "get_work_schedule")
			if !ok || fn == nil {
				return nil, errors.New("hr_holidays.services.get_work_schedule not available")
			}
			s, found, err := fn(c.Context, id)
			if err != nil || !found {
				return nil, err
			}
			return scheduleMap(s), nil
		})
	})

	regCtx("search_work_schedules", `search_work_schedules({ query?, limit? }) -> { results: [...] }`, func(_ scriptenv.Ctx) scriptenv.Binding {
		return scriptenv.Func(func(c scriptenv.Ctx, args ...any) (any, error) {
			q, limit := parseSearchArgs(args)
			fn, ok := c.App.GetItem[hrhol.SearchWorkSchedulesFunc]("hr_holidays", "services", "search_work_schedules")
			if !ok || fn == nil {
				return nil, errors.New("hr_holidays.services.search_work_schedules not available")
			}
			rows, err := fn(c.Context, hrhol.WorkScheduleFilter{Query: q, Limit: limit})
			if err != nil {
				return nil, err
			}
			results := make([]map[string]any, 0, len(rows))
			for _, s := range rows {
				results = append(results, scheduleMap(s))
			}
			return map[string]any{"results": results}, nil
		})
	})

	regCtx("create_work_schedule", `create_work_schedule({ name, is_default?, timezone?, weekly_off_days?, work_start?, work_end?, expected_hours?, auto_timeout?, weekend_ot_multiplier?, holiday_ot_multiplier? }) -> { id, ... }`, func(_ scriptenv.Ctx) scriptenv.Binding {
		return scriptenv.Func(func(c scriptenv.Ctx, args ...any) (any, error) {
			obj, err := requireObjectArg("create_work_schedule", args)
			if err != nil {
				return nil, err
			}
			in, err := parseWorkScheduleWrite(obj)
			if err != nil {
				return nil, err
			}
			fn, ok := c.App.GetItem[hrhol.CreateWorkScheduleFunc]("hr_holidays", "services", "create_work_schedule")
			if !ok || fn == nil {
				return nil, errors.New("hr_holidays.services.create_work_schedule not available")
			}
			s, err := fn(c.Context, in)
			if err != nil {
				return nil, err
			}
			return scheduleMap(s), nil
		})
	})

	regCtx("update_work_schedule", `update_work_schedule({ id, name, is_default?, timezone?, weekly_off_days?, work_start?, work_end?, expected_hours?, auto_timeout?, weekend_ot_multiplier?, holiday_ot_multiplier? }) -> { id, ... }`, func(_ scriptenv.Ctx) scriptenv.Binding {
		return scriptenv.Func(func(c scriptenv.Ctx, args ...any) (any, error) {
			obj, err := requireObjectArg("update_work_schedule", args)
			if err != nil {
				return nil, err
			}
			id, ok := asInt64(obj["id"])
			if !ok || id <= 0 {
				return nil, errors.New("update_work_schedule requires a positive work_schedule id")
			}
			in, err := parseWorkScheduleWrite(obj)
			if err != nil {
				return nil, err
			}
			fn, ok := c.App.GetItem[hrhol.UpdateWorkScheduleFunc]("hr_holidays", "services", "update_work_schedule")
			if !ok || fn == nil {
				return nil, errors.New("hr_holidays.services.update_work_schedule not available")
			}
			s, err := fn(c.Context, id, in)
			if err != nil {
				return nil, err
			}
			return scheduleMap(s), nil
		})
	})

	regCtx("effective_schedule", `effective_schedule({ user_id? }) -> { id, name, is_default, timezone, weekly_off_days, ... }`, func(_ scriptenv.Ctx) scriptenv.Binding {
		return scriptenv.Func(func(c scriptenv.Ctx, args ...any) (any, error) {
			uid := extractUserID(c, args)
			fn, ok := c.App.GetItem[hrhol.EffectiveScheduleFunc]("hr_holidays", "services", "effective_schedule")
			if !ok || fn == nil {
				return nil, errors.New("hr_holidays.services.effective_schedule not available")
			}
			s, err := fn(c.Context, uid)
			if err != nil {
				return nil, err
			}
			return scheduleMap(s), nil
		})
	})

	regCtx("resolve_day", `resolve_day({ user_id?, date }) -> { date, day_type, is_working_day, expected_hours, ot_multiplier, auto_timeout }`, func(_ scriptenv.Ctx) scriptenv.Binding {
		return scriptenv.Func(func(c scriptenv.Ctx, args ...any) (any, error) {
			obj, err := requireObjectArg("resolve_day", args)
			if err != nil {
				return nil, err
			}
			uid := extractUserID(c, args)
			dt, err := parseReqDate(obj, "date")
			if err != nil {
				return nil, err
			}
			fn, ok := c.App.GetItem[hrhol.ResolveDayFunc]("hr_holidays", "services", "resolve_day")
			if !ok || fn == nil {
				return nil, errors.New("hr_holidays.services.resolve_day not available")
			}
			d, err := fn(c.Context, uid, dt)
			if err != nil {
				return nil, err
			}
			return resolvedDayMap(d), nil
		})
	})

	regCtx("resolve_range", `resolve_range({ user_id?, from, to }) -> { days: [...] }`, func(_ scriptenv.Ctx) scriptenv.Binding {
		return scriptenv.Func(func(c scriptenv.Ctx, args ...any) (any, error) {
			obj, err := requireObjectArg("resolve_range", args)
			if err != nil {
				return nil, err
			}
			uid := extractUserID(c, args)
			from, err := parseReqDate(obj, "from")
			if err != nil {
				return nil, err
			}
			to, err := parseReqDate(obj, "to")
			if err != nil {
				return nil, err
			}
			fn, ok := c.App.GetItem[hrhol.ResolveRangeFunc]("hr_holidays", "services", "resolve_range")
			if !ok || fn == nil {
				return nil, errors.New("hr_holidays.services.resolve_range not available")
			}
			days, err := fn(c.Context, uid, from, to)
			if err != nil {
				return nil, err
			}
			out := make([]map[string]any, 0, len(days))
			for _, d := range days {
				out = append(out, resolvedDayMap(d))
			}
			return map[string]any{"days": out}, nil
		})
	})

	// --- Holidays ---
	regCtx("get_holiday", `get_holiday({ id }) -> { id, title, description, date, kind } | nil`, func(_ scriptenv.Ctx) scriptenv.Binding {
		return scriptenv.Func(func(c scriptenv.Ctx, args ...any) (any, error) {
			id, err := parseIDArg("get_holiday", "holiday", args)
			if err != nil {
				return nil, err
			}
			fn, ok := c.App.GetItem[hrhol.GetHolidayFunc]("hr_holidays", "services", "get_holiday")
			if !ok || fn == nil {
				return nil, errors.New("hr_holidays.services.get_holiday not available")
			}
			h, found, err := fn(c.Context, id)
			if err != nil || !found {
				return nil, err
			}
			return holidayMap(h), nil
		})
	})

	regCtx("search_holidays", `search_holidays({ query?, kind?, from?, to?, limit? }) -> { results: [...] }`, func(_ scriptenv.Ctx) scriptenv.Binding {
		return scriptenv.Func(func(c scriptenv.Ctx, args ...any) (any, error) {
			var f hrhol.HolidayFilter
			f.Limit = 20
			if len(args) > 0 && args[0] != nil {
				obj, err := requireObjectArg("search_holidays", args)
				if err != nil {
					return nil, err
				}
				f.Query, _ = obj["query"].(string)
				f.Kind, _ = obj["kind"].(string)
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
			fn, ok := c.App.GetItem[hrhol.SearchHolidaysFunc]("hr_holidays", "services", "search_holidays")
			if !ok || fn == nil {
				return nil, errors.New("hr_holidays.services.search_holidays not available")
			}
			rows, err := fn(c.Context, f)
			if err != nil {
				return nil, err
			}
			results := make([]map[string]any, 0, len(rows))
			for _, h := range rows {
				results = append(results, holidayMap(h))
			}
			return map[string]any{"results": results}, nil
		})
	})

	regCtx("create_holiday", `create_holiday({ title, date, kind?, description? }) -> { id, title, description, date, kind }`, func(_ scriptenv.Ctx) scriptenv.Binding {
		return scriptenv.Func(func(c scriptenv.Ctx, args ...any) (any, error) {
			obj, err := requireObjectArg("create_holiday", args)
			if err != nil {
				return nil, err
			}
			in, err := parseHolidayWrite(obj)
			if err != nil {
				return nil, err
			}
			fn, ok := c.App.GetItem[hrhol.CreateHolidayFunc]("hr_holidays", "services", "create_holiday")
			if !ok || fn == nil {
				return nil, errors.New("hr_holidays.services.create_holiday not available")
			}
			h, err := fn(c.Context, in)
			if err != nil {
				return nil, err
			}
			return holidayMap(h), nil
		})
	})

	regCtx("update_holiday", `update_holiday({ id, title, date, kind?, description? }) -> { id, title, description, date, kind }`, func(_ scriptenv.Ctx) scriptenv.Binding {
		return scriptenv.Func(func(c scriptenv.Ctx, args ...any) (any, error) {
			obj, err := requireObjectArg("update_holiday", args)
			if err != nil {
				return nil, err
			}
			id, ok := asInt64(obj["id"])
			if !ok || id <= 0 {
				return nil, errors.New("update_holiday requires a positive holiday id")
			}
			in, err := parseHolidayWrite(obj)
			if err != nil {
				return nil, err
			}
			fn, ok := c.App.GetItem[hrhol.UpdateHolidayFunc]("hr_holidays", "services", "update_holiday")
			if !ok || fn == nil {
				return nil, errors.New("hr_holidays.services.update_holiday not available")
			}
			h, err := fn(c.Context, id, in)
			if err != nil {
				return nil, err
			}
			return holidayMap(h), nil
		})
	})

	// --- Off blocks ---
	regCtx("get_off_block", `get_off_block({ id }) -> { id, user_id, title, kind, start_time, end_time } | nil`, func(_ scriptenv.Ctx) scriptenv.Binding {
		return scriptenv.Func(func(c scriptenv.Ctx, args ...any) (any, error) {
			id, err := parseIDArg("get_off_block", "off_block", args)
			if err != nil {
				return nil, err
			}
			fn, ok := c.App.GetItem[hrhol.GetOffBlockFunc]("hr_holidays", "services", "get_off_block")
			if !ok || fn == nil {
				return nil, errors.New("hr_holidays.services.get_off_block not available")
			}
			b, found, err := fn(c.Context, id)
			if err != nil || !found {
				return nil, err
			}
			return offBlockMap(b, usersLib.Location(app, c.Context)), nil
		})
	})

	regCtx("search_off_blocks", `search_off_blocks({ query?, user_id?, kind?, from?, to?, limit? }) -> { results: [...] }`, func(_ scriptenv.Ctx) scriptenv.Binding {
		return scriptenv.Func(func(c scriptenv.Ctx, args ...any) (any, error) {
			var f hrhol.OffBlockFilter
			f.Limit = 20
			if len(args) > 0 && args[0] != nil {
				obj, err := requireObjectArg("search_off_blocks", args)
				if err != nil {
					return nil, err
				}
				f.Query, _ = obj["query"].(string)
				f.Kind, _ = obj["kind"].(string)
				if uid, ok := asInt64(obj["user_id"]); ok && uid > 0 {
					f.UserID = &uid
				}
				f.From, err = optDateTimePtr(obj, "from")
				if err != nil {
					return nil, err
				}
				f.To, err = optDateTimePtr(obj, "to")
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
			fn, ok := c.App.GetItem[hrhol.SearchOffBlocksFunc]("hr_holidays", "services", "search_off_blocks")
			if !ok || fn == nil {
				return nil, errors.New("hr_holidays.services.search_off_blocks not available")
			}
			rows, err := fn(c.Context, f)
			if err != nil {
				return nil, err
			}
			loc := usersLib.Location(app, c.Context)
			results := make([]map[string]any, 0, len(rows))
			for _, b := range rows {
				results = append(results, offBlockMap(b, loc))
			}
			return map[string]any{"results": results}, nil
		})
	})

	regCtx("create_off_block", `create_off_block({ user_id?, title, kind?, start_time, end_time }) -> { id, ... }`, func(_ scriptenv.Ctx) scriptenv.Binding {
		return scriptenv.Func(func(c scriptenv.Ctx, args ...any) (any, error) {
			obj, err := requireObjectArg("create_off_block", args)
			if err != nil {
				return nil, err
			}
			in, err := parseOffBlockWrite(obj)
			if err != nil {
				return nil, err
			}
			fn, ok := c.App.GetItem[hrhol.CreateOffBlockFunc]("hr_holidays", "services", "create_off_block")
			if !ok || fn == nil {
				return nil, errors.New("hr_holidays.services.create_off_block not available")
			}
			b, err := fn(c.Context, in)
			if err != nil {
				return nil, err
			}
			return offBlockMap(b, usersLib.Location(app, c.Context)), nil
		})
	})

	regCtx("update_off_block", `update_off_block({ id, user_id?, title, kind?, start_time, end_time }) -> { id, ... }`, func(_ scriptenv.Ctx) scriptenv.Binding {
		return scriptenv.Func(func(c scriptenv.Ctx, args ...any) (any, error) {
			obj, err := requireObjectArg("update_off_block", args)
			if err != nil {
				return nil, err
			}
			id, ok := asInt64(obj["id"])
			if !ok || id <= 0 {
				return nil, errors.New("update_off_block requires a positive off_block id")
			}
			in, err := parseOffBlockWrite(obj)
			if err != nil {
				return nil, err
			}
			fn, ok := c.App.GetItem[hrhol.UpdateOffBlockFunc]("hr_holidays", "services", "update_off_block")
			if !ok || fn == nil {
				return nil, errors.New("hr_holidays.services.update_off_block not available")
			}
			b, err := fn(c.Context, id, in)
			if err != nil {
				return nil, err
			}
			return offBlockMap(b, usersLib.Location(app, c.Context)), nil
		})
	})
}

func installHITLBindings(app *core.App) error {
	regHITL, ok := app.GetItem[scriptenv.RegisterHITLFunc]("script_env", "services", "register_hitl")
	if !ok || regHITL == nil {
		return nil
	}

	if err := regHITL(scriptenv.HITLBinding{
		Name: "delete_work_schedule",
		Doc:  "delete_work_schedule({ id }) -> { deleted, id }  // requires human approval",
		Format: func(ctx context.Context, a *core.App, args []any) (templ.Component, error) {
			id, err := parseIDArg("delete_work_schedule", "work_schedule", args)
			if err != nil {
				return nil, err
			}
			rows := [][2]string{{"Work schedule ID", fmt.Sprintf("#%d", id)}}
			if fn, ok := a.GetItem[hrhol.GetWorkScheduleFunc]("hr_holidays", "services", "get_work_schedule"); ok && fn != nil {
				if s, found, err := fn(ctx, id); err == nil && found {
					rows = append(rows, [2]string{"Name", s.Name}, [2]string{"Timezone", s.Timezone})
				}
			}
			return deleteCard("Delete work schedule", rows), nil
		},
		Run: func(ctx context.Context, a *core.App, _ *int64, args []any) (any, error) {
			id, err := parseIDArg("delete_work_schedule", "work_schedule", args)
			if err != nil {
				return nil, err
			}
			fn, ok := a.GetItem[hrhol.DeleteWorkScheduleFunc]("hr_holidays", "services", "delete_work_schedule")
			if !ok || fn == nil {
				return nil, errors.New("hr_holidays.services.delete_work_schedule not available")
			}
			if err := fn(ctx, id); err != nil {
				return nil, err
			}
			return map[string]any{"deleted": true, "id": id}, nil
		},
	}); err != nil {
		return err
	}

	if err := regHITL(scriptenv.HITLBinding{
		Name: "delete_holiday",
		Doc:  "delete_holiday({ id }) -> { deleted, id }  // requires human approval",
		Format: func(ctx context.Context, a *core.App, args []any) (templ.Component, error) {
			id, err := parseIDArg("delete_holiday", "holiday", args)
			if err != nil {
				return nil, err
			}
			rows := [][2]string{{"Holiday ID", fmt.Sprintf("#%d", id)}}
			if fn, ok := a.GetItem[hrhol.GetHolidayFunc]("hr_holidays", "services", "get_holiday"); ok && fn != nil {
				if h, found, err := fn(ctx, id); err == nil && found {
					rows = append(rows, [2]string{"Title", h.Title}, [2]string{"Date", h.Date.Format("2006-01-02")}, [2]string{"Kind", h.Kind})
				}
			}
			return deleteCard("Delete holiday", rows), nil
		},
		Run: func(ctx context.Context, a *core.App, _ *int64, args []any) (any, error) {
			id, err := parseIDArg("delete_holiday", "holiday", args)
			if err != nil {
				return nil, err
			}
			fn, ok := a.GetItem[hrhol.DeleteHolidayFunc]("hr_holidays", "services", "delete_holiday")
			if !ok || fn == nil {
				return nil, errors.New("hr_holidays.services.delete_holiday not available")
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
		Name: "delete_off_block",
		Doc:  "delete_off_block({ id }) -> { deleted, id }  // requires human approval",
		Format: func(ctx context.Context, a *core.App, args []any) (templ.Component, error) {
			id, err := parseIDArg("delete_off_block", "off_block", args)
			if err != nil {
				return nil, err
			}
			rows := [][2]string{{"Off block ID", fmt.Sprintf("#%d", id)}}
			if fn, ok := a.GetItem[hrhol.GetOffBlockFunc]("hr_holidays", "services", "get_off_block"); ok && fn != nil {
				if b, found, err := fn(ctx, id); err == nil && found {
					rows = append(rows, [2]string{"Title", b.Title}, [2]string{"Kind", b.Kind})
				}
			}
			return deleteCard("Delete off block", rows), nil
		},
		Run: func(ctx context.Context, a *core.App, _ *int64, args []any) (any, error) {
			id, err := parseIDArg("delete_off_block", "off_block", args)
			if err != nil {
				return nil, err
			}
			fn, ok := a.GetItem[hrhol.DeleteOffBlockFunc]("hr_holidays", "services", "delete_off_block")
			if !ok || fn == nil {
				return nil, errors.New("hr_holidays.services.delete_off_block not available")
			}
			if err := fn(ctx, id); err != nil {
				return nil, err
			}
			return map[string]any{"deleted": true, "id": id}, nil
		},
	})
}

func deleteCard(title string, rows [][2]string) templ.Component {
	var b strings.Builder
	fmt.Fprintf(&b, `<div style="display:flex;flex-direction:column;gap:0.25rem;font-size:0.75rem;"><div style="font-weight:600;color:var(--lariv-error,#ef4444);">%s</div>`, html.EscapeString(title))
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

// --- Parsing & map helpers ---

func parseWorkScheduleWrite(obj map[string]any) (hrhol.WorkScheduleWrite, error) {
	name, _ := obj["name"].(string)
	if strings.TrimSpace(name) == "" {
		return hrhol.WorkScheduleWrite{}, errors.New("name is required")
	}
	out := hrhol.WorkScheduleWrite{Name: strings.TrimSpace(name)}
	out.IsDefault, _ = obj["is_default"].(bool)
	out.Timezone, _ = obj["timezone"].(string)
	if raw, ok := obj["weekly_off_days"].([]any); ok {
		for _, item := range raw {
			if n, ok := asInt64(item); ok {
				out.WeeklyOffDays = append(out.WeeklyOffDays, int16(n))
			}
		}
	}
	var err error
	out.WorkStart, err = optClockPtr(obj, "work_start")
	if err != nil {
		return hrhol.WorkScheduleWrite{}, err
	}
	out.WorkEnd, err = optClockPtr(obj, "work_end")
	if err != nil {
		return hrhol.WorkScheduleWrite{}, err
	}
	out.ExpectedHours, err = optDurationPtr(obj, "expected_hours")
	if err != nil {
		return hrhol.WorkScheduleWrite{}, err
	}
	out.AutoTimeout, err = optDurationPtr(obj, "auto_timeout")
	if err != nil {
		return hrhol.WorkScheduleWrite{}, err
	}
	if v, ok := asFloat64(obj["weekend_ot_multiplier"]); ok {
		out.WeekendOTMultiplier = v
	}
	if v, ok := asFloat64(obj["holiday_ot_multiplier"]); ok {
		out.HolidayOTMultiplier = v
	}
	return out, nil
}

func parseHolidayWrite(obj map[string]any) (hrhol.HolidayWrite, error) {
	title, _ := obj["title"].(string)
	if strings.TrimSpace(title) == "" {
		return hrhol.HolidayWrite{}, errors.New("title is required")
	}
	dt, err := parseReqDate(obj, "date")
	if err != nil {
		return hrhol.HolidayWrite{}, err
	}
	desc, _ := obj["description"].(string)
	kind, _ := obj["kind"].(string)
	return hrhol.HolidayWrite{Title: strings.TrimSpace(title), Description: strings.TrimSpace(desc), Date: dt, Kind: strings.TrimSpace(kind)}, nil
}

func parseOffBlockWrite(obj map[string]any) (hrhol.OffBlockWrite, error) {
	title, _ := obj["title"].(string)
	if strings.TrimSpace(title) == "" {
		return hrhol.OffBlockWrite{}, errors.New("title is required")
	}
	st, err := optDateTimePtr(obj, "start_time")
	if err != nil || st == nil {
		return hrhol.OffBlockWrite{}, errors.New("start_time must be RFC3339 or YYYY-MM-DDTHH:MM")
	}
	et, err := optDateTimePtr(obj, "end_time")
	if err != nil || et == nil {
		return hrhol.OffBlockWrite{}, errors.New("end_time must be RFC3339 or YYYY-MM-DDTHH:MM")
	}
	var uid *int64
	if v, ok := asInt64(obj["user_id"]); ok && v > 0 {
		uid = &v
	}
	kind, _ := obj["kind"].(string)
	return hrhol.OffBlockWrite{UserID: uid, Title: strings.TrimSpace(title), Kind: strings.TrimSpace(kind), StartTime: *st, EndTime: *et}, nil
}

func scheduleMap(s hrhol.WorkSchedule) map[string]any {
	var ws, we, exp, auto any
	if s.WorkStart != nil {
		ws = s.WorkStart.Format("15:04")
	}
	if s.WorkEnd != nil {
		we = s.WorkEnd.Format("15:04")
	}
	if s.ExpectedHours != nil {
		exp = s.ExpectedHours.String()
	}
	if s.AutoTimeout != nil {
		auto = s.AutoTimeout.String()
	}
	days := make([]int64, 0, len(s.WeeklyOffDays))
	for _, d := range s.WeeklyOffDays {
		days = append(days, int64(d))
	}
	return map[string]any{
		"id":                    s.ID,
		"name":                  s.Name,
		"is_default":            s.IsDefault,
		"timezone":              s.Timezone,
		"weekly_off_days":       days,
		"work_start":            ws,
		"work_end":              we,
		"expected_hours":        exp,
		"auto_timeout":          auto,
		"weekend_ot_multiplier": s.WeekendOTMultiplier,
		"holiday_ot_multiplier": s.HolidayOTMultiplier,
	}
}

func resolvedDayMap(d hrhol.ResolvedDay) map[string]any {
	return map[string]any{
		"date":           d.DateKey,
		"day_type":       string(d.DayType),
		"is_working_day": d.IsWorkingDay,
		"expected_hours": d.ExpectedHours.String(),
		"ot_multiplier":  d.OTMultiplier,
		"auto_timeout":   d.AutoTimeout.String(),
	}
}

func holidayMap(h hrhol.Holiday) map[string]any {
	return map[string]any{
		"id":          h.ID,
		"title":       h.Title,
		"description": h.Description,
		"date":        h.Date.Format("2006-01-02"),
		"kind":        h.Kind,
	}
}

func offBlockMap(b hrhol.OffBlockRecord, loc *time.Location) map[string]any {
	var uid any
	if b.UserID != nil {
		uid = *b.UserID
	}
	return map[string]any{
		"id":         b.ID,
		"user_id":    uid,
		"title":      b.Title,
		"kind":       b.Kind,
		"start_time": b.StartTime.In(loc).Format(time.RFC3339),
		"end_time":   b.EndTime.In(loc).Format(time.RFC3339),
	}
}

func extractUserID(c scriptenv.Ctx, args []any) int64 {
	if len(args) > 0 && args[0] != nil {
		if obj, ok := args[0].(map[string]any); ok {
			if uid, ok := asInt64(obj["user_id"]); ok && uid > 0 {
				return uid
			}
		}
	}
	if fn, ok := c.App.GetItem[func(context.Context) (int64, string, bool, bool)]("users", "current_user"); ok && fn != nil {
		if uid, _, _, ok := fn(c.Context); ok && uid > 0 {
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

func parseSearchArgs(args []any) (string, int) {
	var q string
	limit := 20
	if len(args) > 0 && args[0] != nil {
		if obj, ok := args[0].(map[string]any); ok {
			q, _ = obj["query"].(string)
			if l, ok := asInt64(obj["limit"]); ok && l > 0 {
				if l > 50 {
					l = 50
				}
				limit = int(l)
			}
		}
	}
	return q, limit
}

func parseReqDate(obj map[string]any, key string) (time.Time, error) {
	t, err := optDatePtr(obj, key)
	if err != nil {
		return time.Time{}, err
	}
	if t == nil {
		return time.Time{}, fmt.Errorf("%s is required (YYYY-MM-DD)", key)
	}
	return *t, nil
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

func optDateTimePtr(obj map[string]any, key string) (*time.Time, error) {
	v, exists := obj[key]
	if !exists || v == nil {
		return nil, nil
	}
	s, ok := v.(string)
	if !ok || strings.TrimSpace(s) == "" {
		return nil, nil
	}
	trimmed := strings.TrimSpace(s)
	for _, layout := range []string{time.RFC3339, "2006-01-02T15:04:05", "2006-01-02T15:04", "2006-01-02"} {
		if t, err := time.Parse(layout, trimmed); err == nil {
			u := t.UTC()
			return &u, nil
		}
	}
	return nil, fmt.Errorf("%s must be RFC3339 or YYYY-MM-DDTHH:MM", key)
}

func optClockPtr(obj map[string]any, key string) (*time.Time, error) {
	v, exists := obj[key]
	if !exists || v == nil {
		return nil, nil
	}
	s, ok := v.(string)
	if !ok || strings.TrimSpace(s) == "" {
		return nil, nil
	}
	trimmed := strings.TrimSpace(s)
	for _, layout := range []string{"15:04:05", "15:04"} {
		if t, err := time.Parse(layout, trimmed); err == nil {
			return &t, nil
		}
	}
	return nil, fmt.Errorf("%s must be HH:MM or HH:MM:SS", key)
}

func optDurationPtr(obj map[string]any, key string) (*time.Duration, error) {
	v, exists := obj[key]
	if !exists || v == nil {
		return nil, nil
	}
	s, ok := v.(string)
	if !ok || strings.TrimSpace(s) == "" {
		return nil, nil
	}
	d, err := time.ParseDuration(strings.TrimSpace(s))
	if err != nil {
		return nil, fmt.Errorf("%s must be a valid duration (e.g. 8h)", key)
	}
	return &d, nil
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
