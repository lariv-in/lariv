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
	{"queue", http.MethodGet, "/dashboard/hr/overtime-queue", overtimeQueueRedirect, "hr_overtime.view"},
	{"queue_pending", http.MethodGet, "/dashboard/hr/overtime-queue/pending", overtimePending, "hr_overtime.view"},
	{"queue_pending_query", httplib.MethodQuery, "/dashboard/hr/overtime-queue/pending", overtimePending, "hr_overtime.view"},
	{"queue_approved", http.MethodGet, "/dashboard/hr/overtime-queue/approved", overtimeApprovedQueue, "hr_overtime.view"},
	{"queue_approved_query", httplib.MethodQuery, "/dashboard/hr/overtime-queue/approved", overtimeApprovedQueue, "hr_overtime.view"},
	{"queue_rejected", http.MethodGet, "/dashboard/hr/overtime-queue/rejected", overtimeRejectedQueue, "hr_overtime.view"},
	{"queue_rejected_query", httplib.MethodQuery, "/dashboard/hr/overtime-queue/rejected", overtimeRejectedQueue, "hr_overtime.view"},
	{"queue_payouts", http.MethodGet, "/dashboard/hr/overtime-queue/payouts", overtimePayouts, "hr_overtime.view"},
	{"queue_scan", http.MethodPost, "/dashboard/hr/overtime-queue/scan", queueScanSubmit, "hr_overtime.mutate"},
	{"queue_bulk_approve_form", http.MethodGet, "/dashboard/hr/overtime-queue/bulk-approve", queueBulkApproveForm, "hr_overtime.mutate"},
	{"queue_bulk_approve", http.MethodPost, "/dashboard/hr/overtime-queue/bulk-approve", queueBulkApproveSubmit, "hr_overtime.mutate"},
	{"queue_bulk_reject_form", http.MethodGet, "/dashboard/hr/overtime-queue/bulk-reject", queueBulkRejectForm, "hr_overtime.mutate"},
	{"queue_bulk_reject", http.MethodPost, "/dashboard/hr/overtime-queue/bulk-reject", queueBulkRejectSubmit, "hr_overtime.mutate"},
	{"queue_detail", http.MethodGet, "/dashboard/hr/overtime-queue/{id}", queueDetail, "hr_overtime.view"},
	{"queue_approve_form", http.MethodGet, "/dashboard/hr/overtime-queue/{id}/approve", queueApproveForm, "hr_overtime.mutate"},
	{"queue_approve", http.MethodPost, "/dashboard/hr/overtime-queue/{id}/approve", queueApproveSubmit, "hr_overtime.mutate"},
	{"queue_reject_form", http.MethodGet, "/dashboard/hr/overtime-queue/{id}/reject", queueRejectForm, "hr_overtime.mutate"},
	{"queue_reject", http.MethodPost, "/dashboard/hr/overtime-queue/{id}/reject", queueRejectSubmit, "hr_overtime.mutate"},
	{"queue_revoke_form", http.MethodGet, "/dashboard/hr/overtime-queue/{id}/revoke", queueRevokeForm, "hr_overtime.mutate"},
	{"queue_revoke", http.MethodPost, "/dashboard/hr/overtime-queue/{id}/revoke", queueRevokeSubmit, "hr_overtime.mutate"},
	{"employee_overview", http.MethodGet, "/dashboard/hr/employees/{id}/overview", employeeOverview, "hr_overtime.view"},
	{"employee_overtime_pending", http.MethodGet, "/dashboard/hr/employees/{id}/overtime/pending", employeeOvertimePending, "hr_overtime.view"},
	{"employee_overtime_pending_query", httplib.MethodQuery, "/dashboard/hr/employees/{id}/overtime/pending", employeeOvertimePending, "hr_overtime.view"},
	{"employee_overtime_approved", http.MethodGet, "/dashboard/hr/employees/{id}/overtime/approved", employeeOvertimeApproved, "hr_overtime.view"},
	{"employee_overtime_approved_query", httplib.MethodQuery, "/dashboard/hr/employees/{id}/overtime/approved", employeeOvertimeApproved, "hr_overtime.view"},
	{"employee_overtime_rejected", http.MethodGet, "/dashboard/hr/employees/{id}/overtime/rejected", employeeOvertimeRejected, "hr_overtime.view"},
	{"employee_overtime_rejected_query", httplib.MethodQuery, "/dashboard/hr/employees/{id}/overtime/rejected", employeeOvertimeRejected, "hr_overtime.view"},
	{"employee_overtime_payouts", http.MethodGet, "/dashboard/hr/employees/{id}/overtime/payouts", employeeOvertimePayouts, "hr_overtime.view"},
	{"employee_salary_basis", http.MethodPost, "/dashboard/hr/employees/{id}/overtime/salary-basis", employeeSalaryBasisSubmit, "hr_overtime.mutate"},
}

// Install registers lariv.hr_overtime migrations, bus services, HTML fragments,
// the HR preferences addon, the pending-overtime startup hook, guarded HTTP routes
// (plus _partial and _nav variants), empty fail-closed allowlists, HR sidebar
// entries, the employee overview detail link, and the dashboard addon tile.
func Install(app *core.App) error {
	if err := installMigration(app); err != nil {
		return err
	}
	installServices(app)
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
	hr.RegisterEmployeeDetailLink(app, hr.EmployeeDetailLink{
		Key:   "overview",
		Title: "Overview",
		Order: 1,
		URL: func(app *core.App, ctx context.Context, id int64) (string, error) {
			return httplib.Path(app, routeOwner, "employee_overview", fmt.Sprint(id))
		},
	})
	hr.RegisterEmployeeDetailLink(app, hr.EmployeeDetailLink{
		Key:   "overtime_pending",
		Title: "Overtime Pending",
		Order: 30,
		URL: func(app *core.App, ctx context.Context, id int64) (string, error) {
			return httplib.Path(app, routeOwner, "employee_overtime_pending", fmt.Sprint(id))
		},
	})
	hr.RegisterEmployeeDetailLink(app, hr.EmployeeDetailLink{
		Key:   "overtime_approved",
		Title: "Overtime Approved",
		Order: 31,
		URL: func(app *core.App, ctx context.Context, id int64) (string, error) {
			return httplib.Path(app, routeOwner, "employee_overtime_approved", fmt.Sprint(id))
		},
	})
	hr.RegisterEmployeeDetailLink(app, hr.EmployeeDetailLink{
		Key:   "overtime_rejected",
		Title: "Overtime Rejected",
		Order: 32,
		URL: func(app *core.App, ctx context.Context, id int64) (string, error) {
			return httplib.Path(app, routeOwner, "employee_overtime_rejected", fmt.Sprint(id))
		},
	})
	hr.RegisterEmployeeDetailLink(app, hr.EmployeeDetailLink{
		Key:   "overtime_payouts",
		Title: "Overtime Payouts",
		Order: 33,
		URL: func(app *core.App, ctx context.Context, id int64) (string, error) {
			return httplib.Path(app, routeOwner, "employee_overtime_payouts", fmt.Sprint(id))
		},
	})
	apps, ok := app.GetItem[*map[string]any]("dashboard", "apps")
	if ok && apps != nil {
		k, _ := httplib.Key(app, routeOwner, "queue_pending")
		(*apps)["p_hr_overtime"] = dashboard.AppTile{Key: "p_hr_overtime", VerboseName: "Overtime", Route: k, Icon: "briefcase", Type: dashboard.PluginTypeAddon, Roles: []string{}}
	}
	return nil
}

func routePath(app *core.App, name string, values ...string) string {
	p, _ := httplib.Path(app, routeOwner, name, values...)
	return p
}
