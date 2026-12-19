package lib

import (
	"fmt"
	"net/http"

	"github.com/lariv-in/lariv/core"
	financecommon "github.com/lariv-in/lariv/plugins/finance_common/lib"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
)

const routeOwner = "finance_taxes"

// AllowAccess is the taxes allowlist. Empty until a deployment grants a role.
const AllowAccess = "finance_taxes.access"

const (
	nameList         = "list"
	nameListQuery    = "list_query"
	nameCreate       = "create"
	nameCreateSubmit = "create_submit"
	nameDetail       = "detail"
	nameEdit         = "edit"
	nameEditSubmit   = "edit_submit"
	nameDelete       = "delete"
	nameDeleteSubmit = "delete_submit"
	nameSelect       = "multi_select"
	nameSelectQuery  = "multi_select_query"
	nameSelected     = "selected"
	nameSelectedQry  = "selected_query"
)

type handlerFunc func(app *core.App, w http.ResponseWriter, r *http.Request)

type routeSpec struct {
	name   string
	method string
	path   string
	handle handlerFunc
}

var routeTable = []routeSpec{
	{nameList, http.MethodGet, "/dashboard/finance-taxes", listPage},
	{nameListQuery, httplib.MethodQuery, "/dashboard/finance-taxes", listPage},
	{nameCreate, http.MethodGet, "/dashboard/finance-taxes/create", createForm},
	{nameCreateSubmit, http.MethodPost, "/dashboard/finance-taxes/create", createSubmit},
	{nameDetail, http.MethodGet, "/dashboard/finance-taxes/t/{id}", detailPage},
	{nameEdit, http.MethodGet, "/dashboard/finance-taxes/t/{id}/edit", editForm},
	{nameEditSubmit, http.MethodPost, "/dashboard/finance-taxes/t/{id}/edit", editSubmit},
	{nameDelete, http.MethodGet, "/dashboard/finance-taxes/t/{id}/delete", deleteForm},
	{nameDeleteSubmit, http.MethodPost, "/dashboard/finance-taxes/t/{id}/delete", deleteSubmit},
	{nameSelect, http.MethodGet, "/dashboard/finance-taxes/multi-select", multiSelectPage},
	{nameSelectQuery, httplib.MethodQuery, "/dashboard/finance-taxes/multi-select", multiSelectPage},
	{nameSelected, http.MethodGet, "/dashboard/finance-taxes/selected", selectedPage},
	{nameSelectedQry, httplib.MethodQuery, "/dashboard/finance-taxes/selected", selectedPage},
}

func installRoutes(app *core.App) error {
	if err := usersLib.SetAllowlist(app, AllowAccess, nil); err != nil {
		return err
	}
	for _, spec := range routeTable {
		if _, err := httplib.Mount(app, routeOwner, spec.name, spec.method, spec.path, guardedHandler(spec.handle)); err != nil {
			return err
		}
		if spec.method == http.MethodGet || spec.method == httplib.MethodQuery {
			if _, err := httplib.Mount(app, routeOwner, spec.name+"_partial", spec.method, httplib.PartialPath(spec.path), guardedHandler(spec.handle)); err != nil {
				return err
			}
		}
		if spec.method == http.MethodGet {
			if _, err := httplib.Mount(app, routeOwner, spec.name+"_nav", spec.method, httplib.NavPath(spec.path), guardedHandler(spec.handle)); err != nil {
				return err
			}
		}
	}
	return nil
}

// guardedHandler wraps handle in users.guards.auth and enforces AllowAccess for
// non-superuser actors. Returning 401/403 directly prevents unauthenticated or
// unauthorized requests from reaching tax handlers.
func guardedHandler(handle handlerFunc) func(*core.App) (http.Handler, error) {
	return func(a *core.App) (http.Handler, error) {
		guard, ok := a.GetItem[func(*core.App, http.Handler) http.Handler]("users", "guards", "auth")
		if !ok || guard == nil {
			return nil, fmt.Errorf("users guard \"auth\" not found in the app bus; is lariv.users installed?")
		}
		inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			actor, ok := actorFromBus(a, r.Context())
			if !ok {
				http.Error(w, "unauthenticated", http.StatusUnauthorized)
				return
			}
			if !actor.Superuser && !usersLib.Allowed(a, AllowAccess, actor.Role) {
				http.Error(w, "forbidden", http.StatusForbidden)
				return
			}
			handle(a, w, r)
		})
		return guard(a, inner), nil
	}
}

func routePath(app *core.App, name string, values ...string) string {
	return financecommon.RoutePath(app, routeOwner, name, values...)
}
