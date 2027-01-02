package lib

import (
	"context"
	"fmt"
	"net/http"

	"github.com/lariv-in/lariv/core"
	dashboard "github.com/lariv-in/lariv/plugins/dashboard/lib"
	hr "github.com/lariv-in/lariv/plugins/hr/lib"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
)

const (
	// AllowView is the users.allowlists key gating overtime list, queue read,
	// payout, employee overview, and manual application routes.
	AllowView = "hr_overtime.view"
	// AllowMutate is the users.allowlists key gating queue scan, approve,
	// reject, revoke, bulk decision, and direct approved-overtime creation routes.
	AllowMutate = "hr_overtime.mutate"
)

var routes = []struct {
	name, method, path string
	h                  func(*core.App, http.ResponseWriter, *http.Request)
	allow              string
}{
	{"overtime", http.MethodGet, "/dashboard/hr/overtime", overtimeOverview, "hr_overtime.view"},
	{"overtime_query", httplib.MethodQuery, "/dashboard/hr/overtime", overtimeOverview, "hr_overtime.view"},
	{"queue_scan", http.MethodPost, "/dashboard/hr/overtime/queue/scan", queueScanSubmit, "hr_overtime.mutate"},
	{"queue_bulk_approve_form", http.MethodGet, "/dashboard/hr/overtime/queue/bulk-approve", queueBulkApproveForm, "hr_overtime.mutate"},
	{"queue_bulk_approve", http.MethodPost, "/dashboard/hr/overtime/queue/bulk-approve", queueBulkApproveSubmit, "hr_overtime.mutate"},
	{"queue_bulk_reject_form", http.MethodGet, "/dashboard/hr/overtime/queue/bulk-reject", queueBulkRejectForm, "hr_overtime.mutate"},
	{"queue_bulk_reject", http.MethodPost, "/dashboard/hr/overtime/queue/bulk-reject", queueBulkRejectSubmit, "hr_overtime.mutate"},
	{"queue_detail", http.MethodGet, "/dashboard/hr/overtime/queue/{id}", queueDetail, "hr_overtime.view"},
	{"queue_approve_form", http.MethodGet, "/dashboard/hr/overtime/queue/{id}/approve", queueApproveForm, "hr_overtime.mutate"},
	{"queue_approve", http.MethodPost, "/dashboard/hr/overtime/queue/{id}/approve", queueApproveSubmit, "hr_overtime.mutate"},
	{"queue_reject_form", http.MethodGet, "/dashboard/hr/overtime/queue/{id}/reject", queueRejectForm, "hr_overtime.mutate"},
	{"queue_reject", http.MethodPost, "/dashboard/hr/overtime/queue/{id}/reject", queueRejectSubmit, "hr_overtime.mutate"},
	{"queue_revoke_form", http.MethodGet, "/dashboard/hr/overtime/queue/{id}/revoke", queueRevokeForm, "hr_overtime.mutate"},
	{"queue_revoke", http.MethodPost, "/dashboard/hr/overtime/queue/{id}/revoke", queueRevokeSubmit, "hr_overtime.mutate"},
	{"employee_overtime", http.MethodGet, "/dashboard/hr/employees/{id}/overtime", employeeOvertime, "hr_overtime.view"},
	{"employee_overtime_query", httplib.MethodQuery, "/dashboard/hr/employees/{id}/overtime", employeeOvertime, "hr_overtime.view"},
	{"employee_rate_expr_form", http.MethodGet, "/dashboard/hr/employees/{id}/overtime/rate-expression", employeeRateExprForm, "hr_overtime.mutate"},
	{"employee_rate_expr", http.MethodPost, "/dashboard/hr/employees/{id}/overtime/rate-expression", employeeRateExprSubmit, "hr_overtime.mutate"},
}

// Install registers lariv.hr_overtime migrations, bus services, HTML fragments,
// visibility hook registries, the HR preferences addon, guarded HTTP routes
// (plus _partial and _nav variants), empty fail-closed allowlists, the HR
// sidebar entry, the employee overtime detail link, and the dashboard addon tile.
func Install(app *core.App) error {
	if err := installMigration(app); err != nil {
		return err
	}
	installServices(app)
	SeedVisibilityHooks(app)
	if err := installFragments(app); err != nil {
		return err
	}
	installPreferencesAddon(app)
	installCOWorker(app)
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
	app.SetItem(hr.SidebarItem{
		Key: "overtime", Section: "overtime", Label: "Overtime", URL: routePath(app, "overtime"), Order: 56, Icon: "clock", Allow: AllowView,
	}, "hr", "sidebar_items", "overtime")
	hr.RegisterEmployeeDetailLink(app, hr.EmployeeDetailLink{
		Key:   "overtime",
		Title: "Overtime",
		Order: 1,
		URL: func(app *core.App, ctx context.Context, id int64) (string, error) {
			return httplib.Path(app, routeOwner, "employee_overtime", fmt.Sprint(id))
		},
	})
	apps, ok := app.GetItem[*map[string]any]("dashboard", "apps")
	if ok && apps != nil {
		k, _ := httplib.Key(app, routeOwner, "overtime")
		(*apps)["p_hr_overtime"] = dashboard.AppTile{Key: "p_hr_overtime", VerboseName: "Overtime", Route: k, Icon: "briefcase", Type: dashboard.PluginTypeAddon, Roles: []string{}}
	}
	return nil
}

func routePath(app *core.App, name string, values ...string) string {
	p, _ := httplib.Path(app, routeOwner, name, values...)
	return p
}
