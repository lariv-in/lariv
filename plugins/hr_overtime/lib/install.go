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
	{"applications", http.MethodGet, "/dashboard/hr/overtime/applications", applications, "hr_overtime.view"},
	{"applications_query", httplib.MethodQuery, "/dashboard/hr/overtime/applications", applications, "hr_overtime.view"},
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
	{"queue", http.MethodGet, "/dashboard/hr/overtime-queue", overtimeQueueRedirect, "hr_overtime.view"},
	{"queue_pending", http.MethodGet, "/dashboard/hr/overtime-queue/pending", overtimePending, "hr_overtime.view"},
	{"queue_pending_query", httplib.MethodQuery, "/dashboard/hr/overtime-queue/pending", overtimePending, "hr_overtime.view"},
	{"queue_approved", http.MethodGet, "/dashboard/hr/overtime-queue/approved", overtimeApprovedQueue, "hr_overtime.view"},
	{"queue_approved_query", httplib.MethodQuery, "/dashboard/hr/overtime-queue/approved", overtimeApprovedQueue, "hr_overtime.view"},
	{"queue_rejected", http.MethodGet, "/dashboard/hr/overtime-queue/rejected", overtimeRejectedQueue, "hr_overtime.view"},
	{"queue_rejected_query", httplib.MethodQuery, "/dashboard/hr/overtime-queue/rejected", overtimeRejectedQueue, "hr_overtime.view"},
	{"queue_payouts", http.MethodGet, "/dashboard/hr/overtime-queue/payouts", overtimePayouts, "hr_overtime.view"},
	{"queue_scan", http.MethodPost, "/dashboard/hr/overtime-queue/scan", queueScanSubmit, "hr_overtime.mutate"},
	{"queue_bulk_approve", http.MethodPost, "/dashboard/hr/overtime-queue/bulk-approve", queueBulkApproveSubmit, "hr_overtime.mutate"},
	{"queue_bulk_reject", http.MethodPost, "/dashboard/hr/overtime-queue/bulk-reject", queueBulkRejectSubmit, "hr_overtime.mutate"},
	{"queue_detail", http.MethodGet, "/dashboard/hr/overtime-queue/{id}", queueDetail, "hr_overtime.view"},
	{"queue_approve_form", http.MethodGet, "/dashboard/hr/overtime-queue/{id}/approve", queueApproveForm, "hr_overtime.mutate"},
	{"queue_approve", http.MethodPost, "/dashboard/hr/overtime-queue/{id}/approve", queueApproveSubmit, "hr_overtime.mutate"},
	{"queue_reject_form", http.MethodGet, "/dashboard/hr/overtime-queue/{id}/reject", queueRejectForm, "hr_overtime.mutate"},
	{"queue_reject", http.MethodPost, "/dashboard/hr/overtime-queue/{id}/reject", queueRejectSubmit, "hr_overtime.mutate"},
	{"queue_revoke_form", http.MethodGet, "/dashboard/hr/overtime-queue/{id}/revoke", queueRevokeForm, "hr_overtime.mutate"},
	{"queue_revoke", http.MethodPost, "/dashboard/hr/overtime-queue/{id}/revoke", queueRevokeSubmit, "hr_overtime.mutate"},
	{"employee_overview", http.MethodGet, "/dashboard/hr/employees/{id}/overview", employeeOverview, "hr_overtime.view"},
}

// Install registers lariv.hr_overtime migrations, HTML fragments, the HR
// preferences addon, the pending-overtime startup hook, guarded HTTP routes
// (plus _partial and _nav variants), empty fail-closed allowlists, HR sidebar
// entries, the employee overview detail link, and the dashboard addon tile.
func Install(app *core.App) error {
	if err := installMigration(app); err != nil {
		return err
	}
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
		Key: "overtime_pending", Section: "overtime", Label: "Overtime Pending", URL: routePath(app, "queue_pending"), Order: 56, Icon: "clock", Allow: AllowView,
	}, "hr", "sidebar_items", "overtime_pending")
	app.SetItem(hr.SidebarItem{
		Key: "overtime_approved_queue", Section: "overtime", Label: "Overtime Approved", URL: routePath(app, "queue_approved"), Order: 57, Icon: "check", Allow: AllowView,
	}, "hr", "sidebar_items", "overtime_approved_queue")
	app.SetItem(hr.SidebarItem{
		Key: "overtime_rejected_queue", Section: "overtime", Label: "Overtime Rejected", URL: routePath(app, "queue_rejected"), Order: 58, Icon: "x", Allow: AllowView,
	}, "hr", "sidebar_items", "overtime_rejected_queue")
	app.SetItem(hr.SidebarItem{
		Key: "overtime_payouts", Section: "overtime", Label: "Overtime Payouts", URL: routePath(app, "queue_payouts"), Order: 59, Icon: "currency-rupee", Allow: AllowView,
	}, "hr", "sidebar_items", "overtime_payouts")
	app.SetItem(hr.SidebarItem{
		Key: "overtime_applications", Section: "overtime", Label: "Manual Applications", URL: routePath(app, "applications"), Order: 60, Icon: "briefcase", Allow: AllowView,
	}, "hr", "sidebar_items", "overtime_applications")
	app.SetItem(hr.SidebarItem{
		Key: "overtime_approved", Section: "overtime", Label: "Manual Approved", URL: routePath(app, "approved"), Order: 61, Icon: "check", Allow: AllowView,
	}, "hr", "sidebar_items", "overtime_approved")
	hr.RegisterEmployeeDetailLink(app, hr.EmployeeDetailLink{
		Key:   "overview",
		Title: "Overview",
		Order: 1,
		URL: func(app *core.App, ctx context.Context, id int64) (string, error) {
			return httplib.Path(app, routeOwner, "employee_overview", fmt.Sprint(id))
		},
	})
	apps, ok := app.GetItem[*map[string]any]("dashboard", "apps")
	if ok && apps != nil {
		k, _ := httplib.Key(app, routeOwner, "applications")
		(*apps)["p_hr_overtime"] = dashboard.AppTile{Key: "p_hr_overtime", VerboseName: "Overtime", Route: k, Icon: "briefcase", Type: dashboard.PluginTypeAddon, Roles: []string{}}
	}
	return nil
}

func routePath(app *core.App, name string, values ...string) string {
	p, _ := httplib.Path(app, routeOwner, name, values...)
	return p
}
