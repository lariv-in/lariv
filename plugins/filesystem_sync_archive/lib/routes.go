package lib

import (
	"fmt"
	"net/http"

	"github.com/lariv-in/lariv/core"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
)

const routeOwner = "filesystem_sync_archive"

const (
	nameForm     = "form"
	nameSubmit   = "submit"
	nameFormIn   = "form_in"
	nameSubmitIn = "submit_in"
	nameProgress = "progress"
)

type handlerFunc func(app *core.App, w http.ResponseWriter, r *http.Request)

type routeSpec struct {
	name   string
	method string
	path   string
	handle handlerFunc
}

func routeSpecs() []routeSpec {
	get, post := httplib.MethodGet, httplib.MethodPost
	const base = "/dashboard/filesystem/archive-sync"
	return []routeSpec{
		{nameForm, get, base, archiveForm},
		{nameSubmit, post, base, archiveSubmit},
		{nameFormIn, get, base + "/in/{parent_id}", archiveForm},
		{nameSubmitIn, post, base + "/in/{parent_id}", archiveSubmit},
		{nameProgress, get, base + "/progress/{progress_id}", progressStream},
	}
}

// installRoutes mounts every route in routeSpecs under /dashboard/filesystem/archive-sync,
// adding _partial (/partials/...) and _nav (/nav/...) variants for every GET route
// (including the SSE progress route).
func installRoutes(app *core.App) error {
	for _, spec := range routeSpecs() {
		if _, err := httplib.Mount(app, routeOwner, spec.name, spec.method, spec.path, guardedHandler(spec)); err != nil {
			return fmt.Errorf("mount %s: %w", spec.name, err)
		}
		if spec.method == http.MethodGet {
			if _, err := httplib.Mount(app, routeOwner, spec.name+"_partial", spec.method, httplib.PartialPath(spec.path), guardedHandler(spec)); err != nil {
				return fmt.Errorf("mount %s partial: %w", spec.name, err)
			}
			if _, err := httplib.Mount(app, routeOwner, spec.name+"_nav", spec.method, httplib.NavPath(spec.path), guardedHandler(spec)); err != nil {
				return fmt.Errorf("mount %s nav: %w", spec.name, err)
			}
		}
	}
	return nil
}

// guardedHandler wraps spec.handle with the users.guards.auth middleware resolved from the bus.
func guardedHandler(spec routeSpec) func(*core.App) (http.Handler, error) {
	return func(a *core.App) (http.Handler, error) {
		guard, ok := a.GetItem[func(*core.App, http.Handler) http.Handler]("users", "guards", "auth")
		if !ok || guard == nil {
			return nil, fmt.Errorf("users guard %q not found in the app bus; is lariv.users installed?", "auth")
		}
		next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			spec.handle(a, w, r)
		})
		return guard(a, next), nil
	}
}
