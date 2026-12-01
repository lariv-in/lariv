package lib

import (
	"net/http"

	"github.com/lariv-in/lariv/core"
	dashboard "github.com/lariv-in/lariv/plugins/dashboard/lib"
	hr "github.com/lariv-in/lariv/plugins/hr/lib"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
)

const (
	AllowView   = "hr_holidays.view"
	AllowMutate = "hr_holidays.mutate"
	AllowImport = "hr_holidays.import"
)

// route table for hr_holidays (raw paths appear only here).
var routes = []struct {
	name, method, path string
	h                  func(*core.App, http.ResponseWriter, *http.Request)
	allow              string
}{
	{"list", http.MethodGet, "/dashboard/hr/holidays", list, "hr_holidays.view"},
	{"list_query", httplib.MethodQuery, "/dashboard/hr/holidays", list, "hr_holidays.view"},
	{"create", http.MethodGet, "/dashboard/hr/holidays/create", createForm, "hr_holidays.mutate"},
	{"create_submit", http.MethodPost, "/dashboard/hr/holidays/create", createSubmit, "hr_holidays.mutate"},
	{"import", http.MethodGet, "/dashboard/hr/holidays/import", importForm, "hr_holidays.import"},
	{"import_submit", http.MethodPost, "/dashboard/hr/holidays/import", importSubmit, "hr_holidays.import"},
	{"detail", http.MethodGet, "/dashboard/hr/holidays/{id}", detail, "hr_holidays.view"},
	{"edit", http.MethodGet, "/dashboard/hr/holidays/{id}/edit", editForm, "hr_holidays.mutate"},
	{"edit_submit", http.MethodPost, "/dashboard/hr/holidays/{id}/edit", editSubmit, "hr_holidays.mutate"},
	{"delete", http.MethodGet, "/dashboard/hr/holidays/{id}/delete", deleteForm, "hr_holidays.mutate"},
	{"delete_submit", http.MethodPost, "/dashboard/hr/holidays/{id}/delete", deleteSubmit, "hr_holidays.mutate"},
}

func Install(app *core.App) error {
	if err := installFragments(app); err != nil {
		return err
	}
	for _, spec := range routes {
		h := func(a *core.App, w http.ResponseWriter, r *http.Request) { spec.h(a, w, r) }
		guard, ok := app.GetItem[func(*core.App, http.Handler) http.Handler]("users", "guards", "auth")
		if !ok || guard == nil {
			// defer guard fetch to request time
			guard = func(a *core.App, next http.Handler) http.Handler { return next }
		}
		name := spec.name
		// fetch guard at route-resolution time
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
				h(a, w, r)
			})
			return g(a, inner), nil
		}
		if _, err := httplib.Mount(app, routeOwner, name, spec.method, spec.path, factory); err != nil {
			return err
		}
		if spec.method == http.MethodGet || spec.method == httplib.MethodQuery {
			if _, err := httplib.Mount(app, routeOwner, name+"_partial", spec.method, httplib.PartialPath(spec.path), factory); err != nil {
				return err
			}
		}
		if spec.method == http.MethodGet {
			if _, err := httplib.Mount(app, routeOwner, name+"_nav", http.MethodGet, httplib.NavPath(spec.path), factory); err != nil {
				return err
			}
		}
	}
	_ = usersLib.SetAllowlist(app, AllowView, []string{})
	_ = usersLib.SetAllowlist(app, AllowMutate, []string{})
	_ = usersLib.SetAllowlist(app, AllowImport, []string{})
	listURL := routePath(app, "list")
	app.SetItem(hr.SidebarItem{Key: "holidays", Section: "holidays", Label: "Holidays", URL: listURL, Order: 30, Icon: "calendar-days", Allow: AllowView}, "hr", "sidebar_items", "holidays")
	addTile(app, "p_hr_holidays", "Holidays", "list", "calendar-days", dashboard.PluginTypeAddon)
	return nil
}

func routePath(app *core.App, name string, values ...string) string {
	p, _ := httplib.Path(app, routeOwner, name, values...)
	return p
}

func addTile(app *core.App, key, verbose, routeName, icon string, typ dashboard.PluginType) {
	apps, ok := app.GetItem[*map[string]any]("dashboard", "apps")
	if !ok || apps == nil {
		return
	}
	k, _ := httplib.Key(app, routeOwner, routeName)
	(*apps)[key] = dashboard.AppTile{Key: key, VerboseName: verbose, Route: k, Icon: icon, Type: typ, Roles: []string{}}
}
