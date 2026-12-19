package lib

import (
	"fmt"
	"net/http"

	"github.com/lariv-in/lariv/core"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
)

const routeOwner = "todo"

// AllowAccess is the todo allowlist. Baseline is admin. Unassigned is excluded. Superuser always passes.
const AllowAccess = "todo.access"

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
	nameWS           = "ws"
)

type handlerFunc func(app *core.App, w http.ResponseWriter, r *http.Request)

type routeSpec struct {
	name    string
	method  string
	path    string
	handle  handlerFunc
	partial bool
}

// routeTable returns the canonical todo route specifications. Entries with partial=false
// (POST submits and the WebSocket endpoint) omit _partial and _nav twin routes.
func routeTable() []routeSpec {
	return []routeSpec{
		{nameList, http.MethodGet, "/dashboard/todo", listPage, true},
		{nameListQuery, httplib.MethodQuery, "/dashboard/todo", listPage, true},
		{nameCreate, http.MethodGet, "/dashboard/todo/create", createForm, true},
		{nameCreateSubmit, http.MethodPost, "/dashboard/todo/create", createSubmit, false},
		{nameDetail, http.MethodGet, "/dashboard/todo/{id}", detailPage, true},
		{nameEdit, http.MethodGet, "/dashboard/todo/{id}/edit", editForm, true},
		{nameEditSubmit, http.MethodPost, "/dashboard/todo/{id}/edit", editSubmit, false},
		{nameDelete, http.MethodGet, "/dashboard/todo/{id}/delete", deleteForm, true},
		{nameDeleteSubmit, http.MethodPost, "/dashboard/todo/{id}/delete", deleteSubmit, false},
		{nameWS, http.MethodGet, "/dashboard/todo/{id}/ws", handleWS, false},
	}
}

func installRoutes(app *core.App) error {
	if err := usersLib.SetAllowlist(app, AllowAccess, []string{usersLib.RoleAdmin}); err != nil {
		return err
	}
	for _, spec := range routeTable() {
		if _, err := httplib.Mount(app, routeOwner, spec.name, spec.method, spec.path, guardedHandler(spec.handle)); err != nil {
			return err
		}
		if !spec.partial {
			continue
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

func roleAllowed(app *core.App, actor usersLib.Actor) bool {
	if actor.Superuser {
		return true
	}
	return usersLib.Allowed(app, AllowAccess, actor.Role)
}

// guardedHandler fetches users.guards.auth from the bus at route resolution time
// and enforces the todo role allowlist (admin, superuser).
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
			if !roleAllowed(a, actor) {
				http.Error(w, "forbidden", http.StatusForbidden)
				return
			}
			handle(a, w, r)
		})
		return guard(a, inner), nil
	}
}
