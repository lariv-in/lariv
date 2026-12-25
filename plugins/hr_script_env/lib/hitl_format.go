package lib

import (
	"context"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"slices"
	"strings"

	"github.com/a-h/templ"
	"github.com/lariv-in/lariv/core"
	hr "github.com/lariv-in/lariv/plugins/hr/lib"
)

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

func maskSecret(s string) string {
	t := strings.TrimSpace(s)
	if len(t) <= 4 {
		return "****"
	}
	return strings.Repeat("*", len(t)-4) + t[len(t)-4:]
}

func employeeChangeRows(obj map[string]any) [][2]string {
	keys := make([]string, 0, len(obj))
	for k := range obj {
		if k == "id" {
			continue
		}
		keys = append(keys, k)
	}
	slices.Sort(keys)
	rows := make([][2]string, 0, len(keys))
	for _, k := range keys {
		val := fmt.Sprintf("%v", obj[k])
		switch k {
		case "aadhar_number", "pan_number", "account_number", "pf_number":
			val = maskSecret(val)
		}
		rows = append(rows, [2]string{k, val})
	}
	return rows
}

func formatCreateEmployeeHITL(_ context.Context, _ *core.App, args []any) (templ.Component, error) {
	obj, err := requireObjectArg("create_employee", args)
	if err != nil {
		return nil, err
	}
	if _, err := parseEmployeeWrite(obj, true); err != nil {
		return nil, err
	}
	return htmlComponent(
		`<div style="font-weight:600;margin-bottom:0.25rem;">Create employee</div>` +
			renderKVRows(employeeChangeRows(obj)),
	), nil
}

func formatUpdateEmployeeHITL(ctx context.Context, a *core.App, args []any) (templ.Component, error) {
	obj, err := requireObjectArg("update_employee", args)
	if err != nil {
		return nil, err
	}
	id, ok := asInt64(obj["id"])
	if !ok || id <= 0 {
		return nil, fmt.Errorf("update_employee requires a positive employee id")
	}
	if _, err := parseEmployeeWrite(obj, false); err != nil {
		return nil, err
	}
	rows := [][2]string{{"Employee ID", fmt.Sprintf("#%d", id)}}
	if fn, ok := a.GetItem[hr.GetEmployeeFunc]("hr", "services", "get_employee"); ok && fn != nil {
		if emp, found, err := fn(ctx, id); err == nil && found {
			rows = append(rows, [2]string{"Name", emp.User.Name}, [2]string{"Employee code", emp.EmployeeCode})
		}
	}
	rows = append(rows, employeeChangeRows(obj)...)
	return htmlComponent(
		fmt.Sprintf(`<div style="font-weight:600;margin-bottom:0.25rem;">Update employee #%d</div>`, id) +
			renderKVRows(rows),
	), nil
}

func employeeHITLFormatter(name, title, warning string) func(context.Context, *core.App, []any) (templ.Component, error) {
	return func(ctx context.Context, app *core.App, args []any) (templ.Component, error) {
		id, err := parseIDArg(name, "employee", args)
		if err != nil {
			return nil, err
		}
		rows := [][2]string{{"Employee ID", fmt.Sprintf("#%d", id)}}
		if fn, ok := app.GetItem[hr.GetEmployeeFunc]("hr", "services", "get_employee"); ok && fn != nil {
			emp, found, err := fn(ctx, id)
			if err != nil {
				return nil, err
			}
			if found {
				rows = append(rows, [2]string{"Name", emp.User.Name}, [2]string{"Employee code", emp.EmployeeCode})
				if emp.User.Email != nil {
					rows = append(rows, [2]string{"Email", *emp.User.Email})
				}
			}
		}
		return htmlComponent(
			fmt.Sprintf(`<div style="font-weight:600;color:var(--lariv-error,#ef4444);margin-bottom:0.25rem;">%s #%d</div>`, html.EscapeString(title), id) +
				fmt.Sprintf(`<div style="font-size:0.75rem;opacity:0.85;margin-bottom:0.25rem;">%s</div>`, html.EscapeString(warning)) +
				renderKVRows(rows),
		), nil
	}
}

func formatCreateExEmployeeHITL(_ context.Context, _ *core.App, args []any) (templ.Component, error) {
	obj, err := requireObjectArg("create_ex_employee", args)
	if err != nil {
		return nil, err
	}
	in, err := parseExEmployeeWrite(obj, true)
	if err != nil {
		return nil, err
	}
	return htmlComponent(
		`<div style="font-weight:600;margin-bottom:0.25rem;">Create ex-employee</div>` +
			renderKVRows([][2]string{
				{"User ID", fmt.Sprintf("#%d", in.UserID)},
				{"Name", in.Name},
				{"Mobile", string(in.Mobile)},
				{"Email", in.Email},
			}),
	), nil
}

func formatUpdateExEmployeeHITL(_ context.Context, _ *core.App, args []any) (templ.Component, error) {
	obj, err := requireObjectArg("update_ex_employee", args)
	if err != nil {
		return nil, err
	}
	id, ok := asInt64(obj["id"])
	if !ok || id <= 0 {
		return nil, fmt.Errorf("update_ex_employee requires a positive ex_employee id")
	}
	in, err := parseExEmployeeWrite(obj, false)
	if err != nil {
		return nil, err
	}
	return htmlComponent(
		fmt.Sprintf(`<div style="font-weight:600;margin-bottom:0.25rem;">Update ex-employee #%d</div>`, id) +
			renderKVRows([][2]string{
				{"Name", in.Name},
				{"Mobile", string(in.Mobile)},
				{"Email", in.Email},
			}),
	), nil
}

func formatDeleteExEmployeeHITL(ctx context.Context, a *core.App, args []any) (templ.Component, error) {
	id, err := parseIDArg("delete_ex_employee", "ex_employee", args)
	if err != nil {
		return nil, err
	}
	rows := [][2]string{{"Ex-employee ID", fmt.Sprintf("#%d", id)}}
	if fn, ok := a.GetItem[hr.GetExEmployeeFunc]("hr", "services", "get_ex_employee"); ok && fn != nil {
		if x, found, err := fn(ctx, id); err == nil && found {
			rows = append(rows, [2]string{"Name", x.Name}, [2]string{"Email", x.Email})
		}
	}
	return htmlComponent(
		`<div style="font-weight:600;color:var(--lariv-error,#ef4444);margin-bottom:0.25rem;">Delete ex-employee</div>` +
			renderKVRows(rows),
	), nil
}

func formatCreateApplicantHITL(_ context.Context, _ *core.App, args []any) (templ.Component, error) {
	obj, err := requireObjectArg("create_applicant", args)
	if err != nil {
		return nil, err
	}
	in, err := parseApplicantWrite(obj, true)
	if err != nil {
		return nil, err
	}
	return htmlComponent(
		`<div style="font-weight:600;margin-bottom:0.25rem;">Create applicant</div>` +
			renderKVRows([][2]string{
				{"User ID", fmt.Sprintf("#%d", in.UserID)},
				{"Name", in.Name},
				{"Mobile", string(in.Mobile)},
				{"Email", in.Email},
			}),
	), nil
}

func formatUpdateApplicantHITL(_ context.Context, _ *core.App, args []any) (templ.Component, error) {
	obj, err := requireObjectArg("update_applicant", args)
	if err != nil {
		return nil, err
	}
	id, ok := asInt64(obj["id"])
	if !ok || id <= 0 {
		return nil, fmt.Errorf("update_applicant requires a positive applicant id")
	}
	in, err := parseApplicantWrite(obj, false)
	if err != nil {
		return nil, err
	}
	return htmlComponent(
		fmt.Sprintf(`<div style="font-weight:600;margin-bottom:0.25rem;">Update applicant #%d</div>`, id) +
			renderKVRows([][2]string{
				{"Name", in.Name},
				{"Mobile", string(in.Mobile)},
				{"Email", in.Email},
			}),
	), nil
}

func formatDeleteApplicantHITL(ctx context.Context, a *core.App, args []any) (templ.Component, error) {
	id, err := parseIDArg("delete_applicant", "applicant", args)
	if err != nil {
		return nil, err
	}
	rows := [][2]string{{"Applicant ID", fmt.Sprintf("#%d", id)}}
	if fn, ok := a.GetItem[hr.GetApplicantFunc]("hr", "services", "get_applicant"); ok && fn != nil {
		if x, found, err := fn(ctx, id); err == nil && found {
			rows = append(rows, [2]string{"Name", x.Name}, [2]string{"Email", x.Email})
		}
	}
	return htmlComponent(
		`<div style="font-weight:600;color:var(--lariv-error,#ef4444);margin-bottom:0.25rem;">Delete applicant</div>` +
			renderKVRows(rows),
	), nil
}

func formatDeleteJobFormHITL(ctx context.Context, a *core.App, args []any) (templ.Component, error) {
	id, err := parseIDArg("delete_job_form", "job_form", args)
	if err != nil {
		return nil, err
	}
	rows := [][2]string{{"Job form ID", fmt.Sprintf("#%d", id)}}
	if fn, ok := a.GetItem[hr.GetJobFormFunc]("hr", "services", "get_job_form"); ok && fn != nil {
		if j, found, err := fn(ctx, id); err == nil && found {
			rows = append(rows, [2]string{"Title", j.JobTitle})
		}
	}
	return htmlComponent(
		`<div style="font-weight:600;color:var(--lariv-error,#ef4444);margin-bottom:0.25rem;">Delete job form</div>` +
			renderKVRows(rows),
	), nil
}

func formatUpdateHRPreferencesHITL(_ context.Context, _ *core.App, args []any) (templ.Component, error) {
	obj, err := requireObjectArg("update_hr_preferences", args)
	if err != nil {
		return nil, err
	}
	b, _ := json.Marshal(obj)
	return htmlComponent(
		`<div style="font-weight:600;margin-bottom:0.25rem;">Update HR preferences</div>` +
			renderKVRows([][2]string{{"Changes", string(b)}}),
	), nil
}

func formatUpdateLeaveCalcPreferencesHITL(_ context.Context, _ *core.App, args []any) (templ.Component, error) {
	obj, err := requireObjectArg("update_leave_calc_preferences", args)
	if err != nil {
		return nil, err
	}
	b, _ := json.Marshal(obj)
	return htmlComponent(
		`<div style="font-weight:600;margin-bottom:0.25rem;">Update leave calculation preferences</div>` +
			renderKVRows([][2]string{{"Changes", string(b)}}),
	), nil
}
