package lib

import (
	"net/http"

	"github.com/lariv-in/lariv/core"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
)

const routeOwner = "mdbook"

const (
	namePrefsGet  = "preferences"
	namePrefsPost = "preferences_post"
	nameBuildPost = "build"
)

type routeHandler func(*core.App, http.ResponseWriter, *http.Request)

func guarded(fn routeHandler) func(*core.App) (http.Handler, error) {
	return func(a *core.App) (http.Handler, error) {
		checked := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			actor, ok := actorFromBus(a, r.Context())
			if !ok || (!actor.Superuser && !usersLib.Allowed(a, AllowAdmin, actor.Role)) {
				http.Error(w, "forbidden", http.StatusForbidden)
				return
			}
			fn(a, w, r)
		})
		return authGuard(a)(a, checked), nil
	}
}

func installRoutes(app *core.App) error {
	if err := usersLib.SetAllowlist(app, AllowAdmin, nil); err != nil {
		return err
	}
	specs := []struct {
		name   string
		method string
		path   string
		fn     routeHandler
	}{
		{namePrefsGet, http.MethodGet, "/dashboard/mdbook/preferences", handlePrefsGet},
		{namePrefsPost, http.MethodPost, "/dashboard/mdbook/preferences", handlePrefsPost},
		{nameBuildPost, http.MethodPost, "/dashboard/mdbook/build", handleBuildPost},
	}
	for _, s := range specs {
		h := guarded(s.fn)
		if _, err := httplib.Mount(app, routeOwner, s.name, s.method, s.path, h); err != nil {
			return err
		}
		if s.method == http.MethodGet {
			if _, err := httplib.Mount(app, routeOwner, s.name+"_partial", s.method, httplib.PartialPath(s.path), h); err != nil {
				return err
			}
			if _, err := httplib.Mount(app, routeOwner, s.name+"_nav", s.method, httplib.NavPath(s.path), h); err != nil {
				return err
			}
		}
	}
	return nil
}
