package lib

import (
	"fmt"
	"net/http"

	"github.com/lariv-in/lariv/core"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
)

const routeOwner = RouteOwner

// route names.
const (
	namePeople       = "people"
	namePeopleQuery  = "people_query"
	nameHrHome       = "hr_home"
	nameEmpCreate    = "employee_create"
	nameEmpCreateSub = "employee_create_submit"
	nameEmpDetail    = "employee_detail"
	nameEmpEdit      = "employee_edit"
	nameEmpEditSub   = "employee_edit_submit"
	nameEmpDelete    = "employee_delete"
	nameEmpDeleteSub = "employee_delete_submit"
	nameEmpTerminate = "employee_terminate"
	nameEmpTermSub   = "employee_terminate_submit"
	nameExCreate     = "ex_employee_create"
	nameExCreateSub  = "ex_employee_create_submit"
	nameExDetail     = "ex_employee_detail"
	namePrefs        = "preferences"
	namePrefsSub     = "preferences_submit"
	nameSelfEmpEdit  = "self_employee_edit"
	nameSelfEmpSub   = "self_employee_edit_submit"
	nameDashboard    = "dashboard"
	nameDashboardSub = "dashboard_submit"
)

type routeSpec struct {
	name   string
	method string
	path   string
	handle handlerFunc
	// allowlist route name for role gating; empty => superuser-only
	allow string
	// replace indicates httplib.Replace
	replace bool
	// public indicates no auth guard
	public bool
	// authOnly requires any signed-in user without an allowlist check
	authOnly bool
}

type handlerFunc func(app *core.App, w http.ResponseWriter, r *http.Request)

func routeTable() []routeSpec {
	return []routeSpec{
		{namePeople, http.MethodGet, "/dashboard/hr/people", peopleHub, AllowHrPeopleView, false, false, false},
		{namePeopleQuery, httplib.MethodQuery, "/dashboard/hr/people", peopleHub, AllowHrPeopleView, false, false, false},
		{nameEmpCreate, http.MethodGet, "/dashboard/hr/employees/create", employeeCreateForm, AllowEmployeeMutate, false, false, false},
		{nameEmpCreateSub, http.MethodPost, "/dashboard/hr/employees/create", employeeCreateSubmit, AllowEmployeeMutate, false, false, false},
		{nameEmpDetail, http.MethodGet, "/dashboard/hr/employees/{id}", employeeDetail, AllowHrPeopleView, false, false, false},
		{nameEmpEdit, http.MethodGet, "/dashboard/hr/employees/{id}/edit", employeeEditForm, AllowEmployeeMutate, false, false, false},
		{nameEmpEditSub, http.MethodPost, "/dashboard/hr/employees/{id}/edit", employeeEditSubmit, AllowEmployeeMutate, false, false, false},
		{nameEmpDelete, http.MethodGet, "/dashboard/hr/employees/{id}/delete", employeeDeleteForm, AllowEmployeeMutate, false, false, false},
		{nameEmpDeleteSub, http.MethodPost, "/dashboard/hr/employees/{id}/delete", employeeDeleteSubmit, AllowEmployeeMutate, false, false, false},
		{nameEmpTerminate, http.MethodGet, "/dashboard/hr/employees/{id}/terminate", employeeTerminateForm, AllowEmployeeMutate, false, false, false},
		{nameEmpTermSub, http.MethodPost, "/dashboard/hr/employees/{id}/terminate", employeeTerminateSubmit, AllowEmployeeMutate, false, false, false},
		{nameExCreate, http.MethodGet, "/dashboard/hr/ex-employees/create", exCreateForm, AllowExEmployeeMutate, false, false, false},
		{nameExCreateSub, http.MethodPost, "/dashboard/hr/ex-employees/create", exCreateSubmit, AllowExEmployeeMutate, false, false, false},
		{nameExDetail, http.MethodGet, "/dashboard/hr/ex-employees/{id}", exDetail, AllowHrPeopleView, false, false, false},
		{nameHrHome, http.MethodGet, "/dashboard/hr", hrHome, AllowHrHome, false, false, false},
		{namePrefs, http.MethodGet, "/dashboard/hr/preferences", preferencesForm, AllowHrPrefsAdmin, false, false, false},
		{namePrefsSub, http.MethodPost, "/dashboard/hr/preferences", preferencesSubmit, AllowHrPrefsAdmin, false, false, false},
		{nameSelfEmpEdit, http.MethodGet, "/dashboard/hr/profile/edit", employeeSelfEditForm, "", false, false, true},
		{nameSelfEmpSub, http.MethodPost, "/dashboard/hr/profile/edit", employeeSelfEditSubmit, "", false, false, true},
	}
}

func installRoutes(app *core.App) error {
	for _, spec := range routeTable() {
		if err := mount(app, spec); err != nil {
			return err
		}
	}
	// Dashboard profile gate overrides. Any signed-in user may open the launchpad;
	// the gate itself sends an incomplete profile to the HR form.
	if _, err := httplib.Replace(app, routeOwner, nameDashboard, http.MethodGet, "/dashboard", authenticated(dashboardGateGet)); err != nil {
		return err
	}
	if _, err := httplib.Replace(app, routeOwner, nameDashboardSub, http.MethodPost, "/dashboard", authenticated(dashboardGatePost)); err != nil {
		return err
	}
	return nil
}

func mount(app *core.App, spec routeSpec) error {
	h := guarded(spec.handle, spec.allow, app)
	if spec.authOnly {
		h = authenticated(spec.handle)
	}
	name := spec.name
	fn := httplib.Mount
	if spec.replace {
		fn = httplib.Replace
	}
	if _, err := fn(app, routeOwner, name, spec.method, spec.path, h); err != nil {
		return err
	}
	if spec.method == http.MethodGet || spec.method == httplib.MethodQuery {
		if _, err := fn(app, routeOwner, name+"_partial", spec.method, httplib.PartialPath(spec.path), h); err != nil {
			return err
		}
	}
	if spec.method == http.MethodGet {
		if _, err := fn(app, routeOwner, name+"_nav", http.MethodGet, httplib.NavPath(spec.path), h); err != nil {
			return err
		}
	}
	return nil
}

// authenticated requires a signed-in user and does not consult an allowlist.
func authenticated(handle handlerFunc) func(*core.App) (http.Handler, error) {
	return func(a *core.App) (http.Handler, error) {
		guard, ok := a.GetItem[func(*core.App, http.Handler) http.Handler]("users", "guards", "auth")
		if !ok || guard == nil {
			return nil, fmt.Errorf("users guard \"auth\" not found in the app bus; is lariv.users installed?")
		}
		inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if _, ok := currentActor(a, r.Context()); !ok {
				http.Error(w, "unauthenticated", http.StatusUnauthorized)
				return
			}
			handle(a, w, r)
		})
		return guard(a, inner), nil
	}
}

func guarded(handle handlerFunc, allow string, app *core.App) func(*core.App) (http.Handler, error) {
	return func(a *core.App) (http.Handler, error) {
		guard, ok := a.GetItem[func(*core.App, http.Handler) http.Handler]("users", "guards", "auth")
		if !ok || guard == nil {
			return nil, fmt.Errorf("users guard \"auth\" not found in the app bus; is lariv.users installed?")
		}
		inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			actor, ok := currentActor(a, r.Context())
			if !ok {
				http.Error(w, "unauthenticated", http.StatusUnauthorized)
				return
			}
			if !actorAllowed(a, allow, actor) {
				http.Error(w, "forbidden", http.StatusForbidden)
				return
			}
			handle(a, w, r)
		})
		return guard(a, inner), nil
	}
}

func actorAllowed(app *core.App, allow string, actor usersLib.Actor) bool {
	if actor.Superuser {
		return true
	}
	if allow == "" {
		return false // superuser only
	}
	return usersLib.Allowed(app, allow, actor.Role)
}

func routePath(app *core.App, name string, values ...string) string {
	p, err := httplib.Path(app, routeOwner, name, values...)
	if err != nil {
		return ""
	}
	return p
}

func seeOther(w http.ResponseWriter, r *http.Request, url string) {
	http.Redirect(w, r, url, http.StatusSeeOther)
}
