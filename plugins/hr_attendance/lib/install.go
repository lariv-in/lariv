package lib

import (
	"context"
	_ "embed"
	"fmt"
	"net/http"

	"github.com/lariv-in/lariv/core"
	dashboard "github.com/lariv-in/lariv/plugins/dashboard/lib"
	hr "github.com/lariv-in/lariv/plugins/hr/lib"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

//go:embed js/lariv-attendance-punch.js
var attendancePunchComponentSource string

const (
	// AllowView gates listing, viewing, and punching attendance records.
	AllowView = "hr_attendance.view"
	// AllowMutate gates manual create, edit, and delete attendance routes.
	AllowMutate = "hr_attendance.mutate"
)

var routes = []struct {
	name, method, path string
	h                  func(*core.App, http.ResponseWriter, *http.Request)
	allow              string
}{
	{"list", http.MethodGet, "/dashboard/hr/attendances", list, "hr_attendance.view"},
	{"list_query", httplib.MethodQuery, "/dashboard/hr/attendances", list, "hr_attendance.view"},
	{"create", http.MethodGet, "/dashboard/hr/attendances/create", createForm, "hr_attendance.mutate"},
	{"create_submit", http.MethodPost, "/dashboard/hr/attendances/create", createSubmit, "hr_attendance.mutate"},
	{"punch_in", http.MethodPost, "/dashboard/hr/attendances/punch-in", punchIn, "hr_attendance.view"},
	{"punch_out", http.MethodPost, "/dashboard/hr/attendances/punch-out", punchOut, "hr_attendance.view"},
	{"detail", http.MethodGet, "/dashboard/hr/attendances/{id}", detail, "hr_attendance.view"},
	{"edit", http.MethodGet, "/dashboard/hr/attendances/{id}/edit", editForm, "hr_attendance.mutate"},
	{"edit_submit", http.MethodPost, "/dashboard/hr/attendances/{id}/edit", editSubmit, "hr_attendance.mutate"},
	{"delete", http.MethodGet, "/dashboard/hr/attendances/{id}/delete", deleteForm, "hr_attendance.mutate"},
	{"delete_submit", http.MethodPost, "/dashboard/hr/attendances/{id}/delete", deleteSubmit, "hr_attendance.mutate"},
	{"employee_attendance", http.MethodGet, "/dashboard/hr/attendances/employees/{id}/list", employeeAttendance, "hr_attendance.view"},
	{"employee_attendance_query", httplib.MethodQuery, "/dashboard/hr/attendances/employees/{id}/list", employeeAttendance, "hr_attendance.view"},
	{"employee_calendar", http.MethodGet, "/dashboard/hr/attendances/employees/{id}/calendar", employeeCalendar, "hr_attendance.view"},
	{"my_calendar", http.MethodGet, "/dashboard/hr/calendar", myCalendar, "hr_attendance.view"},
}

func registerComponents(app *core.App) error {
	return webcomponents.Register(app, webcomponents.Component{
		Tag:    "lariv-attendance-punch",
		Source: attendancePunchComponentSource,
	})
}

// Install registers the lariv-attendance-punch web component, HTML fragments,
// 11 route specs (22 mounted handlers), fail-closed allowlists, HR sidebar item,
// dashboard addon tile, and the startup hook for the auto-timeout worker.
func Install(app *core.App) error {
	installServices(app)
	if err := registerComponents(app); err != nil {
		return err
	}
	if err := installFragments(app); err != nil {
		return err
	}
	for _, spec := range routes {
		factory := func(a *core.App) (http.Handler, error) {
			g, ok := a.GetItem[func(*core.App, http.Handler) http.Handler]("users", "guards", "auth")
			if !ok || g == nil {
				g = func(a *core.App, n http.Handler) http.Handler { return n }
			}
			allow := spec.allow
			inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				actor, ok := hr.CurrentActor(a, r.Context())
				if !ok {
					http.Error(w, "unauthenticated", http.StatusUnauthorized)
					return
				}
				if !actor.Superuser && !hr.Allowed(a, allow, actor.Role) {
					http.Error(w, "forbidden", http.StatusForbidden)
					return
				}
				spec.h(a, w, r)
			})
			return g(a, inner), nil
		}
		if _, err := httplib.Mount(app, routeOwner, spec.name, spec.method, spec.path, factory); err != nil {
			return err
		}
		if spec.method == http.MethodGet || spec.method == httplib.MethodQuery {
			if _, err := httplib.Mount(app, routeOwner, spec.name+"_partial", spec.method, httplib.PartialPath(spec.path), factory); err != nil {
				return err
			}
		}
		if spec.method == http.MethodGet {
			if _, err := httplib.Mount(app, routeOwner, spec.name+"_nav", http.MethodGet, httplib.NavPath(spec.path), factory); err != nil {
				return err
			}
		}
	}
	_ = usersLib.SetAllowlist(app, AllowView, []string{})
	_ = usersLib.SetAllowlist(app, AllowMutate, []string{})
	app.SetItem(hr.SidebarItem{Key: "calendar", Section: "calendar", Label: "Calendar", URL: routePath(app, "my_calendar"), Order: 30, Icon: "calendar", Allow: AllowView, VisibleFor: hr.SelfService}, "hr", "sidebar_items", "calendar")
	app.SetItem(hr.SidebarItem{Key: "attendance", Section: "attendance", Label: "Attendance", URL: routePath(app, "list"), Order: 40, Icon: "clock", Allow: AllowView}, "hr", "sidebar_items", "attendance")
	hr.RegisterEmployeeDetailLink(app, hr.EmployeeDetailLink{
		Key:   "attendance",
		Title: "Attendance",
		Order: 10,
		URL: func(app *core.App, ctx context.Context, id int64) (string, error) {
			return httplib.Path(app, routeOwner, "employee_attendance", fmt.Sprint(id))
		},
	})
	hr.RegisterEmployeeDetailLink(app, hr.EmployeeDetailLink{
		Key:   "calendar",
		Title: "Calendar",
		Order: 11,
		URL: func(app *core.App, ctx context.Context, id int64) (string, error) {
			return httplib.Path(app, routeOwner, "employee_calendar", fmt.Sprint(id))
		},
	})
	apps, ok := app.GetItem[*map[string]any]("dashboard", "apps")
	if ok && apps != nil {
		k, _ := httplib.Key(app, routeOwner, "list")
		(*apps)["p_hr_attendance"] = dashboard.AppTile{Key: "p_hr_attendance", VerboseName: "Attendance", Route: k, Icon: "clock", Type: dashboard.PluginTypeAddon, Roles: []string{}}
	}
	installTimeoutWorker(app)
	return nil
}

func routePath(app *core.App, name string, values ...string) string {
	p, _ := httplib.Path(app, routeOwner, name, values...)
	return p
}
