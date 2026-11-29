package lib

import (
	"fmt"
	"net/http"

	"github.com/lariv-in/lariv/core"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
)

// routeOwner is the bus namespace under which companies mounts its routes.
const routeOwner = "companies"

const (
	nameList         = "list"
	nameListQuery    = "list_query"
	nameCreate       = "create"
	nameCreateSubmit = "create_submit"
	nameSelect       = "select"
	nameSelectQuery  = "select_query"
	nameDetail       = "detail"
	nameEdit         = "edit"
	nameEditSubmit   = "edit_submit"
	nameDelete       = "delete"
	nameDeleteSubmit = "delete_submit"
	nameMemberAdd    = "member_add"
	nameMemberRemove = "member_remove"
)

type handlerFunc func(app *core.App, w http.ResponseWriter, r *http.Request)

type routeSpec struct {
	name   string
	method string
	path   string
	handle handlerFunc
}

// routeTable is the single source of truth for all companies URL paths.
var routeTable = []routeSpec{
	{nameList, http.MethodGet, "/dashboard/companies", listPage},
	{nameListQuery, httplib.MethodQuery, "/dashboard/companies", listPage},
	{nameCreate, http.MethodGet, "/dashboard/companies/create", createForm},
	{nameCreateSubmit, http.MethodPost, "/dashboard/companies/create", createSubmit},
	{nameSelect, http.MethodGet, "/dashboard/companies/pick", selectPage},
	{nameSelectQuery, httplib.MethodQuery, "/dashboard/companies/pick", selectPage},
	{nameDetail, http.MethodGet, "/dashboard/companies/{id}", detailPage},
	{nameEdit, http.MethodGet, "/dashboard/companies/{id}/edit", editForm},
	{nameEditSubmit, http.MethodPost, "/dashboard/companies/{id}/edit", editSubmit},
	{nameDelete, http.MethodGet, "/dashboard/companies/{id}/delete", deleteForm},
	{nameDeleteSubmit, http.MethodPost, "/dashboard/companies/{id}/delete", deleteSubmit},
	{nameMemberAdd, http.MethodPost, "/dashboard/companies/{id}/members", memberAddSubmit},
	{nameMemberRemove, http.MethodPost, "/dashboard/companies/{id}/members/{membership_id}/remove", memberRemoveSubmit},
}

func installRoutes(app *core.App) error {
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

func roleAllowed(actor usersLib.Actor) bool {
	if actor.Superuser {
		return true
	}
	return actor.Role == usersLib.RoleUnassigned || actor.Role == usersLib.RoleAdmin
}

// guardedHandler fetches users.guards.auth from the bus at route resolution time
// and enforces the companies role allowlist (unassigned, admin, superuser).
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
			if !roleAllowed(actor) {
				http.Error(w, "forbidden", http.StatusForbidden)
				return
			}
			handle(a, w, r)
		})
		return guard(a, inner), nil
	}
}

func routePath(app *core.App, name string, values ...string) string {
	p, err := httplib.Path(app, routeOwner, name, values...)
	if err != nil {
		return ""
	}
	return p
}
