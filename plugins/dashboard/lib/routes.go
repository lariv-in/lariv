package lib

import (
	"log"
	"net/http"

	"github.com/lariv-in/lariv/core"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
)

// routeOwner is the bus namespace under which dashboard mounts its routes.
const routeOwner = "dashboard"

// Names of the dashboard routes on the bus.
const (
	nameHome      = "home"
	nameLaunchpad = "launchpad"
)

type handlerFunc func(*core.App, http.ResponseWriter, *http.Request)

// installRoutes mounts the root page and the launchpad. The raw paths appear only here.
func installRoutes(app *core.App) error {
	if _, err := httplib.Mount(app, routeOwner, nameHome, http.MethodGet, "/{$}", guarded(home, "optional_auth")); err != nil {
		return err
	}
	if _, err := httplib.Mount(app, routeOwner, nameLaunchpad, http.MethodGet, "/dashboard", guarded(launchpad, "auth")); err != nil {
		return err
	}
	_, err := httplib.Mount(app, routeOwner, nameLaunchpad+"_nav", http.MethodGet, httplib.NavPath("/dashboard"), guarded(launchpad, "auth"))
	return err
}

// guarded builds a handler whose users guard, named by guardKey, is fetched from the bus when the
// route is resolved. dashboard never imports users.
func guarded(handle handlerFunc, guardKey string) func(*core.App) (http.Handler, error) {
	return func(a *core.App) (http.Handler, error) {
		g, err := usersGuard(a, guardKey)
		if err != nil {
			return nil, err
		}
		next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			handle(a, w, r)
		})
		return g(a, next), nil
	}
}

// home sends a logged-in request to the launchpad and everyone else to login.
func home(app *core.App, w http.ResponseWriter, r *http.Request) {
	roleOf, err := usersRole(app)
	if err != nil {
		serverError(w, err)
		return
	}
	_, _, loggedIn := roleOf(r.Context())
	var path string
	if loggedIn {
		path, err = httplib.Path(app, routeOwner, nameLaunchpad)
	} else {
		path, err = httplib.Path(app, "users", "login")
	}
	if err != nil {
		serverError(w, err)
		return
	}
	http.Redirect(w, r, path, http.StatusSeeOther)
}

// launchpad renders the document shell or nav partial. Its apps fragment reads the session itself.
func launchpad(app *core.App, w http.ResponseWriter, r *http.Request) {
	req := r.WithContext(httplib.ContextWithApp(r.Context(), app))
	name := fragDocument
	if httplib.IsNav(r) {
		name = fragNav
	}
	httplib.HTMLFragHandler(name).ServeHTTP(w, req)
}

func serverError(w http.ResponseWriter, err error) {
	log.Printf("dashboard: %v", err)
	http.Error(w, "internal error", http.StatusInternalServerError)
}
