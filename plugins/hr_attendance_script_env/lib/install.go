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
	hr "github.com/lariv-in/lariv/plugins/hr/lib"
	hratt "github.com/lariv-in/lariv/plugins/hr_attendance/lib"
	scriptenv "github.com/lariv-in/lariv/plugins/script_env/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
)

// Install registers attendance script_env bindings and HITL-gated manual CRUD bindings.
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

	regCtx("get_attendance", `get_attendance({ id }) -> { id, user_id, started_at, ended_at, started_position, ended_position } | nil`, func(_ scriptenv.Ctx) scriptenv.Binding {
		return scriptenv.Func(func(c scriptenv.Ctx, args ...any) (any, error) {
			id, err := parseIDArg("get_attendance", "attendance", args)
			if err != nil {
				return nil, err
			}
			fn, ok := c.App.GetItem[hratt.GetAttendanceFunc]("hr_attendance", "services", "get_attendance")
			if !ok || fn == nil {
				return nil, errors.New("hr_attendance.services.get_attendance not available")
			}
			a, found, err := fn(c.Context, id)
			if err != nil || !found {
				return nil, err
			}
			return attendanceMap(a, usersLib.Location(app, c.Context)), nil
		})
	})

	regCtx("search_attendances", `search_attendances({ user_id?, from?, to?, open_only?, limit? }) -> { results: [{ id, user_id, started_at, ended_at, started_position, ended_position }] }`, func(_ scriptenv.Ctx) scriptenv.Binding {
		return scriptenv.Func(func(c scriptenv.Ctx, args ...any) (any, error) {
			var filter hratt.AttendanceFilter
			filter.Limit = 20
			if len(args) > 0 && args[0] != nil {
				obj, err := requireObjectArg("search_attendances", args)
				if err != nil {
					return nil, err
				}
				if uid, ok := asInt64(obj["user_id"]); ok && uid > 0 {
					filter.UserID = uid
				}
				if f, err := optTimePtr(obj, "from"); err != nil {
					return nil, err
				} else {
					filter.From = f
				}
				if t, err := optTimePtr(obj, "to"); err != nil {
					return nil, err
				} else {
					filter.To = t
				}
				if openOnly, ok := obj["open_only"].(bool); ok {
					filter.OpenOnly = openOnly
				}
				if l, ok := asInt64(obj["limit"]); ok && l > 0 {
					if l > 50 {
						l = 50
					}
					filter.Limit = int(l)
				}
			}
			fn, ok := c.App.GetItem[hratt.SearchAttendancesFunc]("hr_attendance", "services", "search_attendances")
			if !ok || fn == nil {
				return nil, errors.New("hr_attendance.services.search_attendances not available")
			}
			rows, err := fn(c.Context, filter)
			if err != nil {
				return nil, err
			}
			loc := usersLib.Location(app, c.Context)
			results := make([]map[string]any, 0, len(rows))
			for _, a := range rows {
				results = append(results, attendanceMap(a, loc))
			}
			return map[string]any{"results": results}, nil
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
		Name:   "create_attendance",
		Doc:    "create_attendance({ user_id, started_at, ended_at?, started_latitude?, started_longitude?, ended_latitude?, ended_longitude? }) -> { id, ... }  // requires human approval",
		Format: formatAttendanceWriteHITL("create_attendance", "Create attendance entry"),
		Run: func(ctx context.Context, a *core.App, _ *int64, args []any) (any, error) {
			obj, err := requireObjectArg("create_attendance", args)
			if err != nil {
				return nil, err
			}
			in, err := parseAttendanceWrite(obj)
			if err != nil {
				return nil, err
			}
			fn, ok := a.GetItem[hratt.CreateAttendanceFunc]("hr_attendance", "services", "create_attendance")
			if !ok || fn == nil {
				return nil, errors.New("hr_attendance.services.create_attendance not available")
			}
			saved, err := fn(ctx, in)
			if err != nil {
				return nil, err
			}
			return attendanceMap(saved, usersLib.Location(a, ctx)), nil
		},
	}); err != nil {
		return err
	}

	if err := regHITL(scriptenv.HITLBinding{
		Name:   "update_attendance",
		Doc:    "update_attendance({ id, user_id, started_at, ended_at?, started_latitude?, started_longitude?, ended_latitude?, ended_longitude? }) -> { id, ... }  // requires human approval",
		Format: formatAttendanceWriteHITL("update_attendance", "Update attendance entry"),
		Run: func(ctx context.Context, a *core.App, _ *int64, args []any) (any, error) {
			obj, err := requireObjectArg("update_attendance", args)
			if err != nil {
				return nil, err
			}
			id, ok := asInt64(obj["id"])
			if !ok || id <= 0 {
				return nil, errors.New("update_attendance requires a positive attendance id")
			}
			in, err := parseAttendanceWrite(obj)
			if err != nil {
				return nil, err
			}
			fn, ok := a.GetItem[hratt.UpdateAttendanceFunc]("hr_attendance", "services", "update_attendance")
			if !ok || fn == nil {
				return nil, errors.New("hr_attendance.services.update_attendance not available")
			}
			saved, err := fn(ctx, id, in)
			if err != nil {
				return nil, err
			}
			return attendanceMap(saved, usersLib.Location(a, ctx)), nil
		},
	}); err != nil {
		return err
	}

	return regHITL(scriptenv.HITLBinding{
		Name:   "delete_attendance",
		Doc:    "delete_attendance({ id }) -> { deleted, id }  // requires human approval",
		Format: formatDeleteAttendanceHITL,
		Run: func(ctx context.Context, a *core.App, _ *int64, args []any) (any, error) {
			id, err := parseIDArg("delete_attendance", "attendance", args)
			if err != nil {
				return nil, err
			}
			fn, ok := a.GetItem[hratt.DeleteAttendanceFunc]("hr_attendance", "services", "delete_attendance")
			if !ok || fn == nil {
				return nil, errors.New("hr_attendance.services.delete_attendance not available")
			}
			if err := fn(ctx, id); err != nil {
				return nil, err
			}
			return map[string]any{"deleted": true, "id": id}, nil
		},
	})
}

func formatAttendanceWriteHITL(name, title string) func(context.Context, *core.App, []any) (templ.Component, error) {
	return func(ctx context.Context, a *core.App, args []any) (templ.Component, error) {
		obj, err := requireObjectArg(name, args)
		if err != nil {
			return nil, err
		}
		in, err := parseAttendanceWrite(obj)
		if err != nil {
			return nil, err
		}
		loc := usersLib.Location(a, ctx)
		rows := [][2]string{
			{"User ID", fmt.Sprintf("#%d", in.UserID)},
			{"Started at", in.StartedAt.In(loc).Format(time.RFC3339)},
		}
		if in.EndedAt != nil {
			rows = append(rows, [2]string{"Ended at", in.EndedAt.In(loc).Format(time.RFC3339)})
		}
		return htmlComponent(fmt.Sprintf(`<div style="font-weight:600;margin-bottom:0.25rem;">%s</div>`, html.EscapeString(title)) + renderKVRows(rows)), nil
	}
}

func formatDeleteAttendanceHITL(ctx context.Context, a *core.App, args []any) (templ.Component, error) {
	id, err := parseIDArg("delete_attendance", "attendance", args)
	if err != nil {
		return nil, err
	}
	rows := [][2]string{{"Attendance ID", fmt.Sprintf("#%d", id)}}
	if fn, ok := a.GetItem[hratt.GetAttendanceFunc]("hr_attendance", "services", "get_attendance"); ok && fn != nil {
		if att, found, err := fn(ctx, id); err == nil && found {
			loc := usersLib.Location(a, ctx)
			rows = append(rows, [2]string{"User ID", fmt.Sprintf("#%d", att.UserID)}, [2]string{"Started at", att.StartedAt.In(loc).Format(time.RFC3339)})
			if att.EndedAt != nil {
				rows = append(rows, [2]string{"Ended at", att.EndedAt.In(loc).Format(time.RFC3339)})
			}
		}
	}
	return htmlComponent(`<div style="font-weight:600;color:var(--lariv-error,#ef4444);margin-bottom:0.25rem;">Delete attendance</div>` + renderKVRows(rows)), nil
}

func htmlComponent(content string) templ.Component {
	return templ.ComponentFunc(func(_ context.Context, w io.Writer) error {
		_, err := io.WriteString(w, content)
		return err
	})
}

func renderKVRows(rows [][2]string) string {
	var b strings.Builder
	b.WriteString(`<div style="display:flex;flex-direction:column;gap:0.25rem;font-size:0.75rem;">`)
	for _, r := range rows {
		if r[1] == "" {
			continue
		}
		fmt.Fprintf(&b, `<div><span style="opacity:0.7;">%s: </span><span>%s</span></div>`, html.EscapeString(r[0]), html.EscapeString(r[1]))
	}
	b.WriteString(`</div>`)
	return b.String()
}

func attendanceMap(a hr.Attendance, loc *time.Location) map[string]any {
	var ended, sPos, ePos any
	if a.EndedAt != nil {
		ended = a.EndedAt.In(loc).Format(time.RFC3339)
	}
	if a.StartedPosition != nil {
		sPos = map[string]any{"latitude": a.StartedPosition.Latitude, "longitude": a.StartedPosition.Longitude}
	}
	if a.EndedPosition != nil {
		ePos = map[string]any{"latitude": a.EndedPosition.Latitude, "longitude": a.EndedPosition.Longitude}
	}
	return map[string]any{
		"id":               a.ID,
		"user_id":          a.UserID,
		"started_at":       a.StartedAt.In(loc).Format(time.RFC3339),
		"ended_at":         ended,
		"started_position": sPos,
		"ended_position":   ePos,
	}
}

func parseAttendanceWrite(obj map[string]any) (hratt.AttendanceWrite, error) {
	uid, ok := asInt64(obj["user_id"])
	if !ok || uid <= 0 {
		return hratt.AttendanceWrite{}, errors.New("user_id must be a positive integer")
	}
	st, err := optTimePtr(obj, "started_at")
	if err != nil || st == nil {
		return hratt.AttendanceWrite{}, errors.New("started_at must be RFC3339 or YYYY-MM-DDTHH:MM")
	}
	et, err := optTimePtr(obj, "ended_at")
	if err != nil {
		return hratt.AttendanceWrite{}, err
	}
	return hratt.AttendanceWrite{
		UserID:          uid,
		StartedAt:       *st,
		EndedAt:         et,
		StartedPosition: optPoint(obj, "started_latitude", "started_longitude"),
		EndedPosition:   optPoint(obj, "ended_latitude", "ended_longitude"),
	}, nil
}

func optPoint(obj map[string]any, latKey, lonKey string) *hr.LocationPoint {
	lat, okLat := asFloat64(obj[latKey])
	lon, okLon := asFloat64(obj[lonKey])
	if !okLat || !okLon {
		return nil
	}
	return &hr.LocationPoint{Latitude: lat, Longitude: lon}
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

func extractLocation(args []any) *hr.LocationPoint {
	if len(args) == 0 || args[0] == nil {
		return nil
	}
	obj, ok := args[0].(map[string]any)
	if !ok {
		return nil
	}
	return optPoint(obj, "latitude", "longitude")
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

func optTimePtr(obj map[string]any, key string) (*time.Time, error) {
	v, exists := obj[key]
	if !exists || v == nil {
		return nil, nil
	}
	s, ok := v.(string)
	if !ok {
		return nil, fmt.Errorf("%s must be a datetime string", key)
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
