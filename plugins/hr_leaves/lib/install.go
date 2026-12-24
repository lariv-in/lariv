package lib

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"log"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lariv-in/lariv/core"
	dashboard "github.com/lariv-in/lariv/plugins/dashboard/lib"
	hr "github.com/lariv-in/lariv/plugins/hr/lib"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

//go:embed js/lariv-leave-type-sync.js
var leaveTypeSyncComponentSource string

const (
	// AllowView is the users.allowlists key gating leave list, create, detail,
	// edit, delete, and approve routes.
	AllowView = "hr_leaves.view"
	// AllowMutate is the users.allowlists key gating reject, revoke-rejection,
	// and revoke-approval routes.
	AllowMutate = "hr_leaves.mutate"
)

var routes = []struct {
	name, method, path string
	h                  func(*core.App, http.ResponseWriter, *http.Request)
	allow              string
}{
	{"applications", http.MethodGet, "/dashboard/hr/leaves/applications", applications, "hr_leaves.view"},
	{"applications_query", httplib.MethodQuery, "/dashboard/hr/leaves/applications", applications, "hr_leaves.view"},
	{"approved", http.MethodGet, "/dashboard/hr/leaves/approved", approved, "hr_leaves.view"},
	{"approved_query", httplib.MethodQuery, "/dashboard/hr/leaves/approved", approved, "hr_leaves.view"},
	{"rejected", http.MethodGet, "/dashboard/hr/leaves/rejected", rejected, "hr_leaves.view"},
	{"rejected_query", httplib.MethodQuery, "/dashboard/hr/leaves/rejected", rejected, "hr_leaves.view"},
	{"journal", http.MethodGet, "/dashboard/hr/leaves/journal", journalList, "hr_leaves.view"},
	{"journal_query", httplib.MethodQuery, "/dashboard/hr/leaves/journal", journalList, "hr_leaves.view"},
	{"journal_recalculate", http.MethodPost, "/dashboard/hr/leaves/journal/recalculate", journalRecalculate, "hr_leaves.mutate"},
	{"journal_edit", http.MethodGet, "/dashboard/hr/leaves/journal/{id}/edit", journalEditForm, "hr_leaves.mutate"},
	{"journal_edit_submit", http.MethodPost, "/dashboard/hr/leaves/journal/{id}/edit", journalEditSubmit, "hr_leaves.mutate"},
	{"journal_delete", http.MethodGet, "/dashboard/hr/leaves/journal/{id}/delete", journalDeleteForm, "hr_leaves.mutate"},
	{"journal_delete_submit", http.MethodPost, "/dashboard/hr/leaves/journal/{id}/delete", journalDeleteSubmit, "hr_leaves.mutate"},
	{"create", http.MethodGet, "/dashboard/hr/leaves/create", createForm, "hr_leaves.view"},
	{"create_submit", http.MethodPost, "/dashboard/hr/leaves/create", createSubmit, "hr_leaves.view"},
	{"eligible_types", http.MethodGet, "/dashboard/hr/leaves/eligible-types", eligibleTypes, "hr_leaves.view"},
	{"detail", http.MethodGet, "/dashboard/hr/leaves/{id}", detail, "hr_leaves.view"},
	{"edit", http.MethodGet, "/dashboard/hr/leaves/{id}/edit", editForm, "hr_leaves.view"},
	{"edit_submit", http.MethodPost, "/dashboard/hr/leaves/{id}/edit", editSubmit, "hr_leaves.view"},
	{"delete", http.MethodGet, "/dashboard/hr/leaves/{id}/delete", deleteForm, "hr_leaves.view"},
	{"delete_submit", http.MethodPost, "/dashboard/hr/leaves/{id}/delete", deleteSubmit, "hr_leaves.view"},
	{"approve", http.MethodGet, "/dashboard/hr/leaves/{id}/approve", approveForm, "hr_leaves.view"},
	{"approve_submit", http.MethodPost, "/dashboard/hr/leaves/{id}/approve", approve, "hr_leaves.view"},
	{"reject", http.MethodGet, "/dashboard/hr/leaves/{id}/reject", rejectForm, "hr_leaves.mutate"},
	{"reject_submit", http.MethodPost, "/dashboard/hr/leaves/{id}/reject", reject, "hr_leaves.mutate"},
	{"revoke_rejection", http.MethodGet, "/dashboard/hr/leaves/{id}/revoke-rejection", revokeRejectionForm, "hr_leaves.mutate"},
	{"revoke_rejection_submit", http.MethodPost, "/dashboard/hr/leaves/{id}/revoke-rejection", revokeRejection, "hr_leaves.mutate"},
	{"revoke_approval", http.MethodGet, "/dashboard/hr/leaves/{id}/revoke-approval", revokeApprovalForm, "hr_leaves.mutate"},
	{"revoke_approval_submit", http.MethodPost, "/dashboard/hr/leaves/{id}/revoke-approval", revokeApprovalSubmit, "hr_leaves.mutate"},
	{"employee_allocations", http.MethodGet, "/dashboard/hr/leaves/employees/{id}/allocations", employeeAllocationsForm, "hr_leaves.view"},
	{"employee_allocations_submit", http.MethodPost, "/dashboard/hr/leaves/employees/{id}/allocations", employeeAllocationsSubmit, "hr_leaves.mutate"},
	{"employee_allocations_run", http.MethodPost, "/dashboard/hr/leaves/employees/{id}/allocations/run", employeeAllocationsRun, "hr_leaves.mutate"},
	{"employee_journal", http.MethodGet, "/dashboard/hr/leaves/employees/{id}/journal", employeeJournal, "hr_leaves.view"},
	{"employee_journal_query", httplib.MethodQuery, "/dashboard/hr/leaves/employees/{id}/journal", employeeJournal, "hr_leaves.view"},
	{"employee_journal_recalculate", http.MethodPost, "/dashboard/hr/leaves/employees/{id}/journal/recalculate", employeeJournalRecalculate, "hr_leaves.mutate"},
}

// Install registers lariv.hr_leaves migrations, bus services, HTML fragments,
// guarded HTTP routes (plus _partial and _nav variants), empty fail-closed
// allowlists, HR sidebar entries, the dashboard addon tile, and the hourly
// leave-accrual startup hook on app.
func Install(app *core.App) error {
	if err := installMigration(app); err != nil {
		return err
	}
	installServices(app)
	if err := installFragments(app); err != nil {
		return err
	}
	if _, ok := app.GetItem[*map[string]webcomponents.Component]("web_components"); ok {
		if err := webcomponents.Register(app, webcomponents.Component{
			Tag:    "lariv-leave-type-sync",
			Source: leaveTypeSyncComponentSource,
		}); err != nil {
			return err
		}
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
	app.SetItem(hr.SidebarItem{
		Key: "leave_applications", Section: "leaves", Label: "Leave Applications", URL: routePath(app, "applications"), Order: 50, Icon: "calendar", Allow: AllowView,
	}, "hr", "sidebar_items", "leave_applications")
	app.SetItem(hr.SidebarItem{
		Key: "leaves_approved", Section: "leaves", Label: "Leaves Approved", URL: routePath(app, "approved"), Order: 51, Icon: "check", Allow: AllowView,
	}, "hr", "sidebar_items", "leaves_approved")
	app.SetItem(hr.SidebarItem{
		Key: "leaves_rejected", Section: "leaves", Label: "Leaves Rejected", URL: routePath(app, "rejected"), Order: 52, Icon: "x", Allow: AllowView,
	}, "hr", "sidebar_items", "leaves_rejected")
	app.SetItem(hr.SidebarItem{
		Key: "leave_journal", Section: "leaves", Label: "Leave Journal", URL: routePath(app, "journal"), Order: 53, Icon: "list", Allow: AllowView,
	}, "hr", "sidebar_items", "leave_journal")
	hr.RegisterEmployeeDetailLink(app, hr.EmployeeDetailLink{
		Key:   "leave_allocations",
		Title: "Leave Allocation",
		Order: 20,
		URL: func(app *core.App, ctx context.Context, id int64) (string, error) {
			return httplib.Path(app, routeOwner, "employee_allocations", fmt.Sprint(id))
		},
	})
	hr.RegisterEmployeeDetailLink(app, hr.EmployeeDetailLink{
		Key:   "leave_journal",
		Title: "Leave Journal",
		Order: 21,
		URL: func(app *core.App, ctx context.Context, id int64) (string, error) {
			return httplib.Path(app, routeOwner, "employee_journal", fmt.Sprint(id))
		},
	})
	apps, ok := app.GetItem[*map[string]any]("dashboard", "apps")
	if ok && apps != nil {
		k, _ := httplib.Key(app, routeOwner, "applications")
		(*apps)["p_hr_leaves"] = dashboard.AppTile{Key: "p_hr_leaves", VerboseName: "Leaves", Route: k, Icon: "calendar", Type: dashboard.PluginTypeAddon, Roles: []string{}}
	}
	httplib.RegisterServeStartup(app, func(a *core.App) error {
		pool, ok := a.GetItem[*pgxpool.Pool]("db", "pg")
		if !ok || pool == nil {
			return errors.New("pg pool not found")
		}
		go func() {
			for {
				if err := EvaluateAccruals(context.Background(), a, pool, time.Now().UTC()); err != nil {
					log.Printf("hr_leaves: leave accrual evaluation failed: %v", err)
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
