package lib

import (
	"fmt"
	"net/http"

	"github.com/lariv-in/lariv/core"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
)

// routeOwner is the bus namespace under which transacting party mounts its routes.
const routeOwner = "transacting_party"

// AllowAccess is the transacting-party allowlist. Empty until a deployment grants a role.
const AllowAccess = "transacting_party.access"

const (
	nameSelect       = "select"
	nameSelectQuery  = "select_query"
	nameCreate       = "create"
	nameCreateSubmit = "create_submit"
)

type handlerFunc func(app *core.App, w http.ResponseWriter, r *http.Request)

type routeSpec struct {
	name   string
	method string
	path   string
	handle handlerFunc
}

// routeTable is the single source of truth for all transacting party URL paths.
var routeTable = []routeSpec{
	{nameSelect, http.MethodGet, "/dashboard/transacting-parties/pick", selectPage},
	{nameSelectQuery, httplib.MethodQuery, "/dashboard/transacting-parties/pick", selectPage},
	{nameCreate, http.MethodGet, "/dashboard/transacting-parties/create", createForm},
	{nameCreateSubmit, http.MethodPost, "/dashboard/transacting-parties/create", createSubmit},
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

func roleAllowed(app *core.App, actor usersLib.Actor) bool {
	if actor.Superuser {
		return true
	}
	return usersLib.Allowed(app, AllowAccess, actor.Role)
}

// guardedHandler fetches users.guards.auth from the bus at route resolution time
// and enforces AllowAccess role checks (superuser-only while the allowlist is empty).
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

func routePath(app *core.App, name string, values ...string) string {
	p, err := httplib.Path(app, routeOwner, name, values...)
	if err != nil {
		return ""
	}
	return p
}
