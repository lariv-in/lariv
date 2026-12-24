package lib

import (
	"context"
	"fmt"
	"html"
	"io"
	"strings"

	"github.com/a-h/templ"
	"github.com/lariv-in/lariv/core"
	hr "github.com/lariv-in/lariv/plugins/hr/lib"
)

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
				rows = append(rows,
					[2]string{"Name", emp.User.Name},
					[2]string{"Employee code", emp.EmployeeCode},
				)
				if emp.User.Email != nil {
					rows = append(rows, [2]string{"Email", *emp.User.Email})
				}
			}
		}
		var b strings.Builder
		fmt.Fprintf(&b, `<div style="display:flex;flex-direction:column;gap:0.25rem;font-size:0.75rem;"><div style="font-weight:600;color:var(--lariv-error,#ef4444);">%s #%d</div>`, html.EscapeString(title), id)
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
		}), nil
	}
}
