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

//go:embed js/lariv-input-salary-structure.js
var salaryStructureComponentSource string

const (
	// AllowView is the users.allowlists key gating salary list and detail routes.
	AllowView = "hr_salary.view"
	// AllowMutate is the users.allowlists key gating employee salary edit routes.
	AllowMutate = "hr_salary.mutate"
)

var routes = []struct {
	name, method, path string
	h                  func(*core.App, http.ResponseWriter, *http.Request)
	allow              string
}{
	{"list", http.MethodGet, "/dashboard/hr/salary", salaryList, AllowView},
	{"list_query", httplib.MethodQuery, "/dashboard/hr/salary", salaryList, AllowView},
	{"employee_salary", http.MethodGet, "/dashboard/hr/employees/{id}/salary", employeeSalaryDetail, AllowView},
	{"employee_salary_edit", http.MethodGet, "/dashboard/hr/employees/{id}/salary/edit", employeeSalaryEditForm, AllowMutate},
	{"employee_salary_edit_submit", http.MethodPost, "/dashboard/hr/employees/{id}/salary/edit", employeeSalaryEditSubmit, AllowMutate},
}

// Install registers lariv.hr_salary migrations, bus services, HTML fragments,
// the custom salary structure web component, the HR preferences addon, the
// employee creation hook, guarded HTTP routes (plus _partial and _nav variants),
// fail-closed allowlists, employee detail link, and dashboard tile.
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
			Tag:    "lariv-input-salary-structure",
			Source: salaryStructureComponentSource,
		}); err != nil {
			return err
		}
	}
	installPreferencesAddon(app)
	hr.RegisterEmployeeCreatedHook(app, hr.EmployeeCreatedHook{
		Key:   Namespace,
		Order: 50,
		Run:   copyDefaultSalaryToEmployee,
	})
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
	hr.RegisterEmployeeDetailLink(app, hr.EmployeeDetailLink{
		Key:   "salary",
		Title: "Salary",
		Order: 40,
		VisibleFor: func(app *core.App, ctx context.Context) bool {
			actor, ok := hr.CurrentActor(app, ctx)
			return ok && (actor.Superuser || hr.Allowed(app, AllowView, actor.Role))
		},
		URL: func(app *core.App, ctx context.Context, id int64) (string, error) {
			return httplib.Path(app, routeOwner, "employee_salary", fmt.Sprint(id))
		},
	})
	apps, ok := app.GetItem[*map[string]any]("dashboard", "apps")
	if ok && apps != nil {
		k, _ := httplib.Key(app, routeOwner, "list")
		(*apps)["p_hr_salary"] = dashboard.AppTile{
			Key:         "p_hr_salary",
			VerboseName: "Salary",
			Route:       k,
			Icon:        "currency-rupee",
			Type:        dashboard.PluginTypeAddon,
			Roles:       []string{},
		}
	}
	return nil
}

func routePath(app *core.App, name string, values ...string) string {
	p, _ := httplib.Path(app, routeOwner, name, values...)
	return p
}
