package lib

import (
	"context"
	"errors"
	"log"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lariv-in/lariv/core"
	dashboard "github.com/lariv-in/lariv/plugins/dashboard/lib"
	hr "github.com/lariv-in/lariv/plugins/hr/lib"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
)

var routes = []struct {
	name, method, path string
	h                  func(*core.App, http.ResponseWriter, *http.Request)
	allow              string
}{
	{"list", http.MethodGet, "/dashboard/hr/leaves", list, "hr_leaves.view"},
	{"list_query", httplib.MethodQuery, "/dashboard/hr/leaves", list, "hr_leaves.view"},
	{"applications", http.MethodGet, "/dashboard/hr/leaves/applications", applications, "hr_leaves.view"},
	{"applications_query", httplib.MethodQuery, "/dashboard/hr/leaves/applications", applications, "hr_leaves.view"},
	{"approved", http.MethodGet, "/dashboard/hr/leaves/approved", approved, "hr_leaves.view"},
	{"approved_query", httplib.MethodQuery, "/dashboard/hr/leaves/approved", approved, "hr_leaves.view"},
	{"rejected", http.MethodGet, "/dashboard/hr/leaves/rejected", rejected, "hr_leaves.view"},
	{"rejected_query", httplib.MethodQuery, "/dashboard/hr/leaves/rejected", rejected, "hr_leaves.view"},
	{"approvals", http.MethodGet, "/dashboard/hr/leaves/approvals", approvals, "hr_leaves.view"},
	{"approvals_query", httplib.MethodQuery, "/dashboard/hr/leaves/approvals", approvals, "hr_leaves.view"},
	{"create", http.MethodGet, "/dashboard/hr/leaves/create", createForm, "hr_leaves.view"},
	{"create_submit", http.MethodPost, "/dashboard/hr/leaves/create", createSubmit, "hr_leaves.view"},
	{"detail", http.MethodGet, "/dashboard/hr/leaves/{id}", detail, "hr_leaves.view"},
	{"edit", http.MethodGet, "/dashboard/hr/leaves/{id}/edit", editForm, "hr_leaves.view"},
	{"edit_submit", http.MethodPost, "/dashboard/hr/leaves/{id}/edit", editSubmit, "hr_leaves.view"},
	{"delete", http.MethodGet, "/dashboard/hr/leaves/{id}/delete", deleteForm, "hr_leaves.view"},
	{"delete_submit", http.MethodPost, "/dashboard/hr/leaves/{id}/delete", deleteSubmit, "hr_leaves.view"},
	{"approve", http.MethodGet, "/dashboard/hr/leaves/{id}/approve", approveForm, "hr_leaves.view"},
	{"approve_submit", http.MethodPost, "/dashboard/hr/leaves/{id}/approve", approve, "hr_leaves.view"},
	{"reject", http.MethodGet, "/dashboard/hr/leaves/{id}/reject", rejectForm, "hr_leaves.mutate"},
	{"reject_submit", http.MethodPost, "/dashboard/hr/leaves/{id}/reject", reject, "hr_leaves.mutate"},
	{"revoke_approval", http.MethodGet, "/dashboard/hr/leaves/{id}/revoke-approval", revokeApprovalForm, "hr_leaves.view"},
	{"revoke_approval_submit", http.MethodPost, "/dashboard/hr/leaves/{id}/revoke-approval", revokeApproval, "hr_leaves.view"},
	{"revoke_rejection", http.MethodGet, "/dashboard/hr/leaves/{id}/revoke-rejection", revokeRejectionForm, "hr_leaves.mutate"},
	{"revoke_rejection_submit", http.MethodPost, "/dashboard/hr/leaves/{id}/revoke-rejection", revokeRejection, "hr_leaves.mutate"},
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
			inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { spec.h(a, w, r) })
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
	_ = usersLib.SetAllowlist(app, "hr_leaves.view", []string{usersLib.RoleUnassigned})
	_ = usersLib.SetAllowlist(app, "hr_leaves.mutate", []string{})
	app.SetItem(hr.SidebarItem{Key: "leaves", Section: "leaves", Label: "Leaves", URL: routePath(app, "list"), Order: 60, Icon: "calendar"}, "hr", "sidebar_items", "leaves")
	app.SetItem(hr.SidebarItem{Key: "leave_approvals", Section: "leaves", Label: "Approve leaves", URL: routePath(app, "approvals"), Order: 61, Icon: "check-square"}, "hr", "sidebar_items", "leave_approvals")
	apps, ok := app.GetItem[*map[string]any]("dashboard", "apps")
	if ok && apps != nil {
		k, _ := httplib.Key(app, routeOwner, "list")
		(*apps)["p_hr_leaves"] = dashboard.AppTile{Key: "p_hr_leaves", VerboseName: "Leaves", Route: k, Icon: "calendar", Type: dashboard.PluginTypeAddon, Roles: []string{usersLib.RoleUnassigned}}
	}
	httplib.RegisterServeStartup(app, func(a *core.App) error {
		pool, ok := a.GetItem[*pgxpool.Pool]("db", "pg")
		if !ok || pool == nil {
			return errors.New("pg pool not found")
		}
		go func() {
			for {
				if err := hr.EvaluateDueLeaves(context.Background(), pool); err != nil {
					log.Printf("hr_leave_calc: leave evaluation failed: %v", err)
				}
				time.Sleep(hr.DurationUntilNextHour(time.Now().UTC()))
			}
		}()
		return nil
	})
	return nil
}

func routePath(app *core.App, name string, values ...string) string {
	p, _ := httplib.Path(app, routeOwner, name, values...)
	return p
}
