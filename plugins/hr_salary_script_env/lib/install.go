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
	hrsalary "github.com/lariv-in/lariv/plugins/hr_salary/lib"
	scriptenv "github.com/lariv-in/lariv/plugins/script_env/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
)

// Install registers salary script_env read bindings and HITL-gated CRUD and
// preferences update bindings.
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

	regCtx("get_employee_salary", `get_employee_salary({ employee_id }) -> { id, employee_id, employee_code, employee_name, gender, basic_salary, salary_structure, hourly_salary, daily_salary, evaluated, created_at, updated_at } | nil`, func(_ scriptenv.Ctx) scriptenv.Binding {
		return scriptenv.Func(func(c scriptenv.Ctx, args ...any) (any, error) {
			empID, err := parseEmployeeIDArg("get_employee_salary", args)
			if err != nil {
				return nil, err
			}
			fn, ok := c.App.GetItem[hrsalary.GetEmployeeSalaryFunc](hrsalary.Namespace, "services", "get_employee_salary")
			if !ok || fn == nil {
				return nil, errors.New("hr_salary.services.get_employee_salary not available")
			}
			rec, found, err := fn(c.Context, empID)
			if err != nil || !found {
				return nil, err
			}
			return salaryMap(rec, usersLib.Location(app, c.Context)), nil
		})
	})

	regCtx("search_employee_salaries", `search_employee_salaries({ query?, limit? }) -> { results: [...] }`, func(_ scriptenv.Ctx) scriptenv.Binding {
		return scriptenv.Func(func(c scriptenv.Ctx, args ...any) (any, error) {
			var query string
			limit := 20
			if len(args) > 0 && args[0] != nil {
				if sl, isSlice := args[0].([]any); isSlice && len(sl) == 0 {
					// Lua encodes empty table {} as []any{}.
				} else {
					obj, err := requireObjectArg("search_employee_salaries", args)
					if err != nil {
						return nil, err
					}
					query, _ = obj["query"].(string)
					if l, ok := asInt64(obj["limit"]); ok && l > 0 {
						if l > 50 {
							l = 50
						}
						limit = int(l)
					}
				}
			}
			fn, ok := c.App.GetItem[hrsalary.SearchEmployeeSalariesFunc](hrsalary.Namespace, "services", "search_employee_salaries")
			if !ok || fn == nil {
				return nil, errors.New("hr_salary.services.search_employee_salaries not available")
			}
			rows, err := fn(c.Context, query, limit)
			if err != nil {
				return nil, err
			}
			loc := usersLib.Location(app, c.Context)
			results := make([]map[string]any, 0, len(rows))
			for _, rec := range rows {
				results = append(results, salaryMap(rec, loc))
			}
			return map[string]any{"results": results}, nil
		})
	})

	regCtx("evaluate_salary", `evaluate_salary({ basic_salary, gender?, salary_structure, hourly_salary?, daily_salary? }) -> { basic_salary, sections, hourly_salary, hourly_salary_set, daily_salary, daily_salary_set }`, func(_ scriptenv.Ctx) scriptenv.Binding {
		return scriptenv.Func(func(c scriptenv.Ctx, args ...any) (any, error) {
			obj, err := requireObjectArg("evaluate_salary", args)
			if err != nil {
				return nil, err
			}
			in, err := parseSalaryInput(obj, hrsalary.SalaryInput{})
			if err != nil {
				return nil, err
			}
			fn, ok := c.App.GetItem[hrsalary.EvaluateSalaryFunc](hrsalary.Namespace, "services", "evaluate_salary")
			if !ok || fn == nil {
				fn = hrsalary.ValidateAndEvaluate
			}
			eval, err := fn(in)
			if err != nil {
				return nil, err
			}
			return evaluatedMap(eval), nil
		})
	})

	regCtx("get_salary_preferences", `get_salary_preferences() -> { default_salary_structure, default_hourly_salary, default_daily_salary }`, func(_ scriptenv.Ctx) scriptenv.Binding {
		return scriptenv.Func(func(c scriptenv.Ctx, _ ...any) (any, error) {
			fn, ok := c.App.GetItem[hrsalary.GetSalaryPreferencesFunc](hrsalary.Namespace, "services", "get_salary_preferences")
			if !ok || fn == nil {
				return nil, errors.New("hr_salary.services.get_salary_preferences not available")
			}
			prefs, err := fn(c.Context)
			if err != nil {
				return nil, err
			}
			return prefsMap(prefs), nil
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
			Name: "create_employee_salary",
			Doc:  "create_employee_salary({ employee_id, basic_salary?, salary_structure?, hourly_salary?, daily_salary? }) -> { id, employee_id, ... }  // defaults structure/rates from preferences; requires human approval",
			Format: func(_ context.Context, _ *core.App, args []any) (templ.Component, error) {
				obj, err := requireObjectArg("create_employee_salary", args)
				if err != nil {
					return nil, err
				}
				return card("Create employee salary", "", [][2]string{
					{"Employee ID", fmt.Sprintf("%v", obj["employee_id"])},
					{"Basic salary", fmt.Sprintf("%v", obj["basic_salary"])},
				}, false), nil
			},
			Run: func(ctx context.Context, a *core.App, _ *int64, args []any) (any, error) {
				obj, err := requireObjectArg("create_employee_salary", args)
				if err != nil {
					return nil, err
				}
				empID, ok := asInt64(obj["employee_id"])
				if !ok || empID <= 0 {
					return nil, errors.New("create_employee_salary requires a positive employee_id")
				}
				getFn, ok := a.GetItem[hrsalary.GetEmployeeSalaryFunc](hrsalary.Namespace, "services", "get_employee_salary")
				if ok && getFn != nil {
					if _, found, gerr := getFn(ctx, empID); gerr == nil && found {
						return nil, fmt.Errorf("salary structure already exists for employee #%d; use update_employee_salary", empID)
					}
				}
				var base hrsalary.SalaryInput
				if prefFn, ok := a.GetItem[hrsalary.GetSalaryPreferencesFunc](hrsalary.Namespace, "services", "get_salary_preferences"); ok && prefFn != nil {
					if prefs, perr := prefFn(ctx); perr == nil {
						base.SalaryStructure = prefs.DefaultSalaryStructure
						base.HourlySalary = prefs.DefaultHourlySalary
						base.DailySalary = prefs.DefaultDailySalary
					}
				}
				in, err := parseSalaryInput(obj, base)
				if err != nil {
					return nil, err
				}
				saveFn, ok := a.GetItem[hrsalary.SaveEmployeeSalaryFunc](hrsalary.Namespace, "services", "save_employee_salary")
				if !ok || saveFn == nil {
					return nil, errors.New("hr_salary.services.save_employee_salary not available")
				}
				saved, err := saveFn(ctx, empID, in)
				if err != nil {
					return nil, err
				}
				return salaryMap(saved, usersLib.Location(a, ctx)), nil
			},
		},
		{
			Name: "update_employee_salary",
			Doc:  "update_employee_salary({ employee_id, basic_salary?, salary_structure?, hourly_salary?, daily_salary? }) -> { id, employee_id, ... }  // partial update; requires human approval",
			Format: func(ctx context.Context, a *core.App, args []any) (templ.Component, error) {
				obj, err := requireObjectArg("update_employee_salary", args)
				if err != nil {
					return nil, err
				}
				rows := [][2]string{{"Employee ID", fmt.Sprintf("%v", obj["employee_id"])}}
				if v, exists := obj["basic_salary"]; exists && v != nil {
					rows = append(rows, [2]string{"Basic salary", fmt.Sprintf("%v", v)})
				}
				if v, exists := obj["hourly_salary"]; exists && v != nil {
					rows = append(rows, [2]string{"Hourly expr", fmt.Sprintf("%v", v)})
				}
				if v, exists := obj["daily_salary"]; exists && v != nil {
					rows = append(rows, [2]string{"Daily expr", fmt.Sprintf("%v", v)})
				}
				return card("Update employee salary", "", rows, false), nil
			},
			Run: func(ctx context.Context, a *core.App, _ *int64, args []any) (any, error) {
				obj, err := requireObjectArg("update_employee_salary", args)
				if err != nil {
					return nil, err
				}
				empID, ok := asInt64(obj["employee_id"])
				if !ok || empID <= 0 {
					return nil, errors.New("update_employee_salary requires a positive employee_id")
				}
				var base hrsalary.SalaryInput
				if getFn, ok := a.GetItem[hrsalary.GetEmployeeSalaryFunc](hrsalary.Namespace, "services", "get_employee_salary"); ok && getFn != nil {
					cur, found, err := getFn(ctx, empID)
					if err != nil {
						return nil, err
					}
					if found {
						base = hrsalary.SalaryInput{
							BasicSalary:     cur.BasicSalary,
							Gender:          cur.Gender,
							SalaryStructure: cur.SalaryStructure,
							HourlySalary:    cur.HourlySalary,
							DailySalary:     cur.DailySalary,
						}
					}
				}
				in, err := parseSalaryInput(obj, base)
				if err != nil {
					return nil, err
				}
				saveFn, ok := a.GetItem[hrsalary.SaveEmployeeSalaryFunc](hrsalary.Namespace, "services", "save_employee_salary")
				if !ok || saveFn == nil {
					return nil, errors.New("hr_salary.services.save_employee_salary not available")
				}
				saved, err := saveFn(ctx, empID, in)
				if err != nil {
					return nil, err
				}
				return salaryMap(saved, usersLib.Location(a, ctx)), nil
			},
		},
		{
			Name: "delete_employee_salary",
			Doc:  "delete_employee_salary({ employee_id }) -> { deleted, employee_id }  // requires human approval",
			Format: func(ctx context.Context, a *core.App, args []any) (templ.Component, error) {
				empID, err := parseEmployeeIDArg("delete_employee_salary", args)
				if err != nil {
					return nil, err
				}
				rows := [][2]string{{"Employee ID", fmt.Sprintf("#%d", empID)}}
				if getFn, ok := a.GetItem[hrsalary.GetEmployeeSalaryFunc](hrsalary.Namespace, "services", "get_employee_salary"); ok && getFn != nil {
					if rec, found, err := getFn(ctx, empID); err == nil && found {
						rows = append(rows,
							[2]string{"Employee", rec.EmployeeName},
							[2]string{"Basic salary", fmt.Sprintf("%.2f", rec.BasicSalary)},
						)
					}
				}
				return card("Delete employee salary", "Permanently deletes this employee's salary structure.", rows, true), nil
			},
			Run: func(ctx context.Context, a *core.App, _ *int64, args []any) (any, error) {
				empID, err := parseEmployeeIDArg("delete_employee_salary", args)
				if err != nil {
					return nil, err
				}
				delFn, ok := a.GetItem[hrsalary.DeleteEmployeeSalaryFunc](hrsalary.Namespace, "services", "delete_employee_salary")
				if !ok || delFn == nil {
					return nil, errors.New("hr_salary.services.delete_employee_salary not available")
				}
				if err := delFn(ctx, empID); err != nil {
					return nil, err
				}
				return map[string]any{"deleted": true, "employee_id": empID}, nil
			},
		},
		{
			Name: "update_salary_preferences",
			Doc:  "update_salary_preferences({ default_salary_structure?, default_hourly_salary?, default_daily_salary? }) -> { default_salary_structure, default_hourly_salary, default_daily_salary }  // partial update; requires human approval",
			Format: func(_ context.Context, _ *core.App, args []any) (templ.Component, error) {
				obj, err := requireObjectArg("update_salary_preferences", args)
				if err != nil {
					return nil, err
				}
				b, _ := json.Marshal(obj)
				return card("Update salary preferences", "", [][2]string{{"Changes", string(b)}}, false), nil
			},
			Run: func(ctx context.Context, a *core.App, _ *int64, args []any) (any, error) {
				obj, err := requireObjectArg("update_salary_preferences", args)
				if err != nil {
					return nil, err
				}
				getFn, ok := a.GetItem[hrsalary.GetSalaryPreferencesFunc](hrsalary.Namespace, "services", "get_salary_preferences")
				if !ok || getFn == nil {
					return nil, errors.New("hr_salary.services.get_salary_preferences not available")
				}
				cur, err := getFn(ctx)
				if err != nil {
					return nil, err
				}
				in := hrsalary.SalaryInput{
					SalaryStructure: cur.DefaultSalaryStructure,
					HourlySalary:    cur.DefaultHourlySalary,
					DailySalary:     cur.DefaultDailySalary,
				}
				if raw, exists := obj["default_salary_structure"]; exists {
					secs, err := parseSalarySections(raw)
					if err != nil {
						return nil, err
					}
					in.SalaryStructure = secs
				}
				if raw, exists := obj["default_hourly_salary"]; exists {
					if raw == nil {
						in.HourlySalary = ""
					} else if s, ok := raw.(string); ok {
						in.HourlySalary = s
					} else {
						return nil, errors.New("default_hourly_salary must be a string or null")
					}
				}
				if raw, exists := obj["default_daily_salary"]; exists {
					if raw == nil {
						in.DailySalary = ""
					} else if s, ok := raw.(string); ok {
						in.DailySalary = s
					} else {
						return nil, errors.New("default_daily_salary must be a string or null")
					}
				}
				saveFn, ok := a.GetItem[hrsalary.SaveSalaryPreferencesFunc](hrsalary.Namespace, "services", "save_salary_preferences")
				if !ok || saveFn == nil {
					return nil, errors.New("hr_salary.services.save_salary_preferences not available")
				}
				if err := saveFn(ctx, in); err != nil {
					return nil, err
				}
				return prefsMap(hrsalary.Preferences{
					DefaultSalaryStructure: in.SalaryStructure,
					DefaultHourlySalary:    strings.TrimSpace(in.HourlySalary),
					DefaultDailySalary:     strings.TrimSpace(in.DailySalary),
				}), nil
			},
		},
		{
			Name: "set_salary_preferences",
			Doc:  "set_salary_preferences({ default_salary_structure, default_hourly_salary?, default_daily_salary? }) -> { default_salary_structure, default_hourly_salary, default_daily_salary }  // full replace; requires human approval",
			Format: func(_ context.Context, _ *core.App, args []any) (templ.Component, error) {
				obj, err := requireObjectArg("set_salary_preferences", args)
				if err != nil {
					return nil, err
				}
				b, _ := json.Marshal(obj)
				return card("Set salary preferences", "Replaces all default salary preferences.", [][2]string{{"Preferences", string(b)}}, false), nil
			},
			Run: func(ctx context.Context, a *core.App, _ *int64, args []any) (any, error) {
				obj, err := requireObjectArg("set_salary_preferences", args)
				if err != nil {
					return nil, err
				}
				in := hrsalary.SalaryInput{SalaryStructure: []hrsalary.SalarySection{}}
				if raw, exists := obj["default_salary_structure"]; exists {
					secs, err := parseSalarySections(raw)
					if err != nil {
						return nil, err
					}
					in.SalaryStructure = secs
				}
				if raw, exists := obj["default_hourly_salary"]; exists && raw != nil {
					s, ok := raw.(string)
					if !ok {
						return nil, errors.New("default_hourly_salary must be a string or null")
					}
					in.HourlySalary = s
				}
				if raw, exists := obj["default_daily_salary"]; exists && raw != nil {
					s, ok := raw.(string)
					if !ok {
						return nil, errors.New("default_daily_salary must be a string or null")
					}
					in.DailySalary = s
				}
				saveFn, ok := a.GetItem[hrsalary.SaveSalaryPreferencesFunc](hrsalary.Namespace, "services", "save_salary_preferences")
				if !ok || saveFn == nil {
					return nil, errors.New("hr_salary.services.save_salary_preferences not available")
				}
				if err := saveFn(ctx, in); err != nil {
					return nil, err
				}
				return prefsMap(hrsalary.Preferences{
					DefaultSalaryStructure: in.SalaryStructure,
					DefaultHourlySalary:    strings.TrimSpace(in.HourlySalary),
					DefaultDailySalary:     strings.TrimSpace(in.DailySalary),
				}), nil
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

func card(title, warning string, rows [][2]string, danger bool) templ.Component {
	style := ""
	if danger {
		style = `color: inherit; font-weight: 700;`
	}
	var b strings.Builder
	fmt.Fprintf(&b, `<div style="display:flex;flex-direction:column;gap:0.25rem;font-size:0.75rem;"><div style="font-weight:600;%s">%s</div>`, style, html.EscapeString(title))
	if warning != "" {
		fmt.Fprintf(&b, `<div style="opacity:0.85;">%s</div>`, html.EscapeString(warning))
	}
	for _, r := range rows {
		if r[1] == "" || r[1] == "<nil>" {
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

func parseSalaryInput(obj map[string]any, base hrsalary.SalaryInput) (hrsalary.SalaryInput, error) {
	out := base
	if raw, exists := obj["basic_salary"]; exists && raw != nil {
		v, ok := asFloat64(raw)
		if !ok {
			return hrsalary.SalaryInput{}, errors.New("basic_salary must be a number")
		}
		out.BasicSalary = v
	}
	if raw, exists := obj["gender"]; exists {
		if raw == nil {
			out.Gender = ""
		} else if s, ok := raw.(string); ok {
			out.Gender = s
		} else {
			return hrsalary.SalaryInput{}, errors.New("gender must be a string")
		}
	}
	if raw, exists := obj["salary_structure"]; exists {
		secs, err := parseSalarySections(raw)
		if err != nil {
			return hrsalary.SalaryInput{}, err
		}
		out.SalaryStructure = secs
	}
	if raw, exists := obj["hourly_salary"]; exists {
		if raw == nil {
			out.HourlySalary = ""
		} else if s, ok := raw.(string); ok {
			out.HourlySalary = s
		} else {
			return hrsalary.SalaryInput{}, errors.New("hourly_salary must be a string or null")
		}
	}
	if raw, exists := obj["daily_salary"]; exists {
		if raw == nil {
			out.DailySalary = ""
		} else if s, ok := raw.(string); ok {
			out.DailySalary = s
		} else {
			return hrsalary.SalaryInput{}, errors.New("daily_salary must be a string or null")
		}
	}
	return out, nil
}

func parseSalarySections(raw any) ([]hrsalary.SalarySection, error) {
	if raw == nil {
		return []hrsalary.SalarySection{}, nil
	}
	if s, ok := raw.(string); ok {
		return hrsalary.ParseSalaryStructureJSON(s)
	}
	b, err := json.Marshal(raw)
	if err != nil {
		return nil, fmt.Errorf("invalid salary_structure: %w", err)
	}
	return hrsalary.ParseSalaryStructureJSON(string(b))
}

func salaryMap(rec hrsalary.EmployeeSalary, loc *time.Location) map[string]any {
	eval := hrsalary.EvaluateBestEffort(hrsalary.SalaryInput{
		BasicSalary:     rec.BasicSalary,
		Gender:          rec.Gender,
		SalaryStructure: rec.SalaryStructure,
		HourlySalary:    rec.HourlySalary,
		DailySalary:     rec.DailySalary,
	})
	var createdAt, updatedAt any
	if rec.CreatedAt != nil {
		createdAt = rec.CreatedAt.In(loc).Format(time.RFC3339)
	}
	if rec.UpdatedAt != nil {
		updatedAt = rec.UpdatedAt.In(loc).Format(time.RFC3339)
	}
	return map[string]any{
		"id":               rec.ID,
		"employee_id":      rec.EmployeeID,
		"employee_code":    rec.EmployeeCode,
		"employee_name":    rec.EmployeeName,
		"gender":           rec.Gender,
		"basic_salary":     rec.BasicSalary,
		"salary_structure": sectionsToAny(rec.SalaryStructure),
		"hourly_salary":    rec.HourlySalary,
		"daily_salary":     rec.DailySalary,
		"evaluated":        evaluatedMap(eval),
		"created_at":       createdAt,
		"updated_at":       updatedAt,
	}
}

func evaluatedMap(eval hrsalary.EvaluatedSalary) map[string]any {
	secs := make([]map[string]any, 0, len(eval.Sections))
	for _, s := range eval.Sections {
		rows := make([]map[string]any, 0, len(s.Rows))
		for _, r := range s.Rows {
			rows = append(rows, map[string]any{
				"name":          r.Name,
				"variable_name": r.VariableName,
				"expression":    r.Expression,
				"currency":      r.Currency,
				"value":         r.Value,
				"error":         r.Error,
			})
		}
		secs = append(secs, map[string]any{
			"section_name": s.SectionName,
			"rows":         rows,
		})
	}
	return map[string]any{
		"basic_salary":        eval.BasicSalary,
		"sections":            secs,
		"hourly_salary":       eval.HourlySalary,
		"hourly_salary_set":   eval.HourlySalarySet,
		"hourly_salary_error": eval.HourlySalaryError,
		"daily_salary":        eval.DailySalary,
		"daily_salary_set":    eval.DailySalarySet,
		"daily_salary_error":  eval.DailySalaryError,
	}
}

func sectionsToAny(sections []hrsalary.SalarySection) []map[string]any {
	out := make([]map[string]any, 0, len(sections))
	for _, s := range sections {
		rows := make([]map[string]any, 0, len(s.Rows))
		for _, r := range s.Rows {
			rows = append(rows, map[string]any{
				"name":          r.Name,
				"variable_name": r.VariableName,
				"expression":    r.Expression,
				"currency":      r.Currency,
			})
		}
		out = append(out, map[string]any{
			"section_name": s.SectionName,
			"rows":         rows,
		})
	}
	return out
}

func prefsMap(p hrsalary.Preferences) map[string]any {
	return map[string]any{
		"default_salary_structure": sectionsToAny(p.DefaultSalaryStructure),
		"default_hourly_salary":    p.DefaultHourlySalary,
		"default_daily_salary":     p.DefaultDailySalary,
	}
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

func parseEmployeeIDArg(name string, args []any) (int64, error) {
	obj, err := requireObjectArg(name, args)
	if err != nil {
		return 0, err
	}
	id, ok := asInt64(obj["employee_id"])
	if !ok || id <= 0 {
		return 0, fmt.Errorf("%s requires a positive employee_id", name)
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
