package lib

import (
	"fmt"
	"net/http"

	"github.com/lariv-in/lariv/core"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
)

// routeOwner is the bus namespace under which logging mounts its routes.
const routeOwner = "logging"

const (
	nameList      = "list"
	nameListQuery = "list_query"
	nameDetail    = "detail"
)

type handlerFunc func(app *core.App, w http.ResponseWriter, r *http.Request)

type routeSpec struct {
	name   string
	method string
	path   string
	handle handlerFunc
}

// routeSpecs is the only place raw logging paths are written.
func routeSpecs() []routeSpec {
	const root = "/dashboard/logs"
	return []routeSpec{
		{nameList, httplib.MethodGet, root, listPage},
		{nameListQuery, httplib.MethodQuery, root, listPage},
		{nameDetail, httplib.MethodGet, root + "/{id}", detailPage},
	}
}

// installRoutes mounts each route spec along with /partials/... (for GET and QUERY)
// and /nav/... (for GET) variants under routeOwner ("logging").
func installRoutes(app *core.App) error {
	for _, spec := range routeSpecs() {
		if _, err := httplib.Mount(app, routeOwner, spec.name, spec.method, spec.path, guardedHandler(spec)); err != nil {
			return fmt.Errorf("mount %s: %w", spec.name, err)
		}
		if spec.method == httplib.MethodGet || spec.method == httplib.MethodQuery {
			if _, err := httplib.Mount(app, routeOwner, spec.name+"_partial", spec.method, httplib.PartialPath(spec.path), guardedHandler(spec)); err != nil {
				return fmt.Errorf("mount %s partial: %w", spec.name, err)
			}
		}
		if spec.method == httplib.MethodGet {
			if _, err := httplib.Mount(app, routeOwner, spec.name+"_nav", spec.method, httplib.NavPath(spec.path), guardedHandler(spec)); err != nil {
				return fmt.Errorf("mount %s nav: %w", spec.name, err)
			}
		}
	}
	return nil
}

// guardedHandler fetches users.guards.auth at route resolution time and enforces
// logging access for superusers and allowed roles.
func guardedHandler(spec routeSpec) func(*core.App) (http.Handler, error) {
	return func(a *core.App) (http.Handler, error) {
		guard, ok := a.GetItem[func(*core.App, http.Handler) http.Handler]("users", "guards", "auth")
		if !ok || guard == nil {
			return nil, fmt.Errorf("users guard %q not found in the app bus; is lariv.users installed?", "auth")
		}
		next := requireLogsAccess(a, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			spec.handle(a, w, r)
		}))
		return guard(a, next), nil
	}
}

func requireLogsAccess(app *core.App, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		actor, ok := actorFromBus(app, r.Context())
		if !ok || !canViewLogs(app, actor) {
			http.Error(w, "you do not have access to this page", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}
