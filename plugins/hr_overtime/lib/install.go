package lib

import (
	"context"
	"net/http"

	"github.com/lariv-in/lariv/core"
	dashboard "github.com/lariv-in/lariv/plugins/dashboard/lib"
	hr "github.com/lariv-in/lariv/plugins/hr/lib"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
)

const (
	AllowView   = "hr_overtime.view"
	AllowMutate = "hr_overtime.mutate"
)

var routes = []struct {
	name, method, path string
	h                  func(*core.App, http.ResponseWriter, *http.Request)
	allow              string
}{
	{"list", http.MethodGet, "/dashboard/hr/overtime", list, "hr_overtime.view"},
	{"list_query", httplib.MethodQuery, "/dashboard/hr/overtime", list, "hr_overtime.view"},
	{"applications", http.MethodGet, "/dashboard/hr/overtime/applications", applications, "hr_overtime.view"},
	{"applications_query", httplib.MethodQuery, "/dashboard/hr/overtime/applications", applications, "hr_overtime.view"},
	{"approvals", http.MethodGet, "/dashboard/hr/overtime/approvals", approvals, "hr_overtime.view"},
	{"approvals_query", httplib.MethodQuery, "/dashboard/hr/overtime/approvals", approvals, "hr_overtime.view"},
	{"approved", http.MethodGet, "/dashboard/hr/overtime/approved", approved, "hr_overtime.view"},
	{"approved_query", httplib.MethodQuery, "/dashboard/hr/overtime/approved", approved, "hr_overtime.view"},
	{"approved_create", http.MethodGet, "/dashboard/hr/overtime/approved/create", approvedCreateForm, "hr_overtime.mutate"},
	{"approved_create_submit", http.MethodPost, "/dashboard/hr/overtime/approved/create", approvedCreateSubmit, "hr_overtime.mutate"},
	{"create", http.MethodGet, "/dashboard/hr/overtime/create", createForm, "hr_overtime.view"},
	{"create_submit", http.MethodPost, "/dashboard/hr/overtime/create", createSubmit, "hr_overtime.view"},
	{"detail", http.MethodGet, "/dashboard/hr/overtime/{id}", detail, "hr_overtime.view"},
	{"edit", http.MethodGet, "/dashboard/hr/overtime/{id}/edit", editForm, "hr_overtime.view"},
	{"edit_submit", http.MethodPost, "/dashboard/hr/overtime/{id}/edit", editSubmit, "hr_overtime.view"},
	{"delete", http.MethodGet, "/dashboard/hr/overtime/{id}/delete", deleteForm, "hr_overtime.view"},
	{"delete_submit", http.MethodPost, "/dashboard/hr/overtime/{id}/delete", deleteSubmit, "hr_overtime.view"},
	{"approve", http.MethodGet, "/dashboard/hr/overtime/{id}/approve", approveForm, "hr_overtime.view"},
	{"approve_submit", http.MethodPost, "/dashboard/hr/overtime/{id}/approve", approveSubmit, "hr_overtime.view"},
	{"reject", http.MethodGet, "/dashboard/hr/overtime/{id}/reject", rejectForm, "hr_overtime.view"},
	{"reject_submit", http.MethodPost, "/dashboard/hr/overtime/{id}/reject", rejectSubmit, "hr_overtime.view"},
	{"revoke_approval", http.MethodGet, "/dashboard/hr/overtime/{id}/revoke-approval", revokeApprovalForm, "hr_overtime.view"},
	{"revoke_approval_submit", http.MethodPost, "/dashboard/hr/overtime/{id}/revoke-approval", revokeApprovalSubmit, "hr_overtime.view"},
	{"revoke_rejection", http.MethodGet, "/dashboard/hr/overtime/{id}/revoke-rejection", revokeRejectionForm, "hr_overtime.view"},
	{"revoke_rejection_submit", http.MethodPost, "/dashboard/hr/overtime/{id}/revoke-rejection", revokeRejectionSubmit, "hr_overtime.view"},
}

func Install(app *core.App) error {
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
	_ = usersLib.SetAllowlist(app, AllowView, []string{usersLib.RoleUnassigned})
	_ = usersLib.SetAllowlist(app, AllowMutate, []string{})
	app.SetItem(hr.SidebarItem{
		Key: "overtime", Section: "overtime", Label: "Overtime", URL: routePath(app, "list"), Order: 60, Icon: "briefcase", Allow: AllowView,
		URLResolver: func(a *core.App, ctx context.Context) string {
			if hr.SelfService(a, ctx) {
				return routePath(a, "applications")
			}
			return routePath(a, "list")
		},
	}, "hr", "sidebar_items", "overtime")
	app.SetItem(hr.SidebarItem{
		Key: "overtime_approvals", Section: "overtime", Label: "Approve overtime", URL: routePath(app, "approvals"), Order: 65, Icon: "check-square",
		Allow: AllowView, VisibleFor: hr.ManagerQueueVisible,
	}, "hr", "sidebar_items", "overtime_approvals")
	apps, ok := app.GetItem[*map[string]any]("dashboard", "apps")
	if ok && apps != nil {
		k, _ := httplib.Key(app, routeOwner, "list")
		(*apps)["p_hr_overtime"] = dashboard.AppTile{Key: "p_hr_overtime", VerboseName: "Overtime", Route: k, Icon: "briefcase", Type: dashboard.PluginTypeAddon, Roles: []string{usersLib.RoleUnassigned}}
	}
	return nil
}

func routePath(app *core.App, name string, values ...string) string {
	p, _ := httplib.Path(app, routeOwner, name, values...)
	return p
}
