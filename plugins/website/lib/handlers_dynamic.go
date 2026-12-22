package lib

import (
	"net/http"

	"github.com/lariv-in/lariv/core"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
)

// handleHome resolves "/" via RouteCache first, then delegates to any prior GET /{$}
// handler captured during installRoutes, and finally redirects logged-in users to
// dashboard.launchpad or anonymous users to users.login.
func handleHome(app *core.App, fallback http.Handler, w http.ResponseWriter, r *http.Request) {
	if cache := CacheFromApp(app); cache != nil {
		if cr, relPath, ok := cache.MatchRequest(r.Context(), "/"); ok {
			if NormalizeRouteType(cr.Route.RouteType) == RouteTypeDirectory {
				renderDirectoryRoute(r.Context(), app, cr, relPath, w, r)
				return
			}
			renderCachedRoute(r.Context(), app, cr, w, r)
			return
		}
	}
	if fallback != nil {
		fallback.ServeHTTP(w, r)
		return
	}
	actor, loggedIn := actorFromBus(app, r.Context())
	var target string
	var err error
	if loggedIn && actor.UserID > 0 {
		target, err = httplib.Path(app, "dashboard", "launchpad")
	} else {
		target, err = httplib.Path(app, "users", "login")
	}
	if err == nil && target != "" {
		http.Redirect(w, r, target, http.StatusSeeOther)
		return
	}
	http.NotFound(w, r)
}

func handleCatchAll(app *core.App, w http.ResponseWriter, r *http.Request) {
	reqPath := r.URL.Path
	if reqPath == "" {
		reqPath = "/"
	}
	if cache := CacheFromApp(app); cache != nil {
		if cr, relPath, ok := cache.MatchRequest(r.Context(), reqPath); ok {
			if NormalizeRouteType(cr.Route.RouteType) == RouteTypeDirectory {
				renderDirectoryRoute(r.Context(), app, cr, relPath, w, r)
				return
			}
			renderCachedRoute(r.Context(), app, cr, w, r)
			return
		}
	}
	http.NotFound(w, r)
}
