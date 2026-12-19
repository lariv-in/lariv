package lib

import (
	"net/http"

	"github.com/lariv-in/lariv/core"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
)

const routeOwner = "website"

const (
	nameHome                = "home"
	nameCatchAll            = "catch_all"
	nameMedia               = "media"
	nameRoutesList          = "routes_list"
	nameRoutesListQuery     = "routes_list_query"
	namePrefsGet            = "preferences"
	namePrefsPost           = "preferences_post"
	nameRoutesCreateGet     = "routes_create"
	nameRoutesCreatePost    = "routes_create_post"
	nameRoutesDetail        = "routes_detail"
	nameRoutesEditGet       = "routes_edit"
	nameRoutesEditPost      = "routes_edit_post"
	nameRoutesDeleteGet     = "routes_delete"
	nameRoutesDeletePost    = "routes_delete_post"
	nameBuilder             = "builder"
	nameBuilderProjectLoad  = "builder_project_load"
	nameBuilderProjectStore = "builder_project_store"
	nameBuilderThemeStore   = "builder_theme_store"
	nameBuilderAssetsUpload = "builder_assets_upload"
)

type routeHandlerFunc func(*core.App, http.ResponseWriter, *http.Request)

func adminHandler(fn routeHandlerFunc) func(*core.App) (http.Handler, error) {
	return func(a *core.App) (http.Handler, error) {
		return requireAdmin(a, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			fn(a, w, r)
		})), nil
	}
}

func publicHandler(fn routeHandlerFunc) func(*core.App) (http.Handler, error) {
	return func(a *core.App) (http.Handler, error) {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			fn(a, w, r)
		}), nil
	}
}

// installRoutes replaces GET /{$} (preserving any prior handler as fallback) and mounts
// 18 public and /dashboard/website* routes, adding _partial variants for every GET/QUERY
// mount and _nav variants for every GET mount (40 registered handlers total).
func installRoutes(app *core.App) error {
	var prevHomeGetter core.AppGetter[httplib.Route]
	if routes, ok := app.GetItem[*map[string]core.AppGetter[httplib.Route]]("routes"); ok && routes != nil {
		prevHomeGetter = (*routes)["GET /{$}"]
	}

	if _, err := httplib.Replace(app, routeOwner, nameHome, http.MethodGet, "/{$}", func(a *core.App) (http.Handler, error) {
		var fallback http.Handler
		if prevHomeGetter != nil {
			if prevRoute, err := prevHomeGetter(a); err == nil {
				fallback = prevRoute.Handler
			}
		}
		return optionalAuthGuard(a)(a, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			handleHome(a, fallback, w, r)
		})), nil
	}); err != nil {
		return err
	}

	mounts := []struct {
		name    string
		method  string
		path    string
		handler func(*core.App) (http.Handler, error)
	}{
		{nameCatchAll, http.MethodGet, "/{path...}", publicHandler(handleCatchAll)},
		{nameMedia, http.MethodGet, "/media/{id}", publicHandler(handlePublicMedia)},
		{nameRoutesList, http.MethodGet, "/dashboard/website", adminHandler(handleRoutesList)},
		{nameRoutesListQuery, httplib.MethodQuery, "/dashboard/website", adminHandler(handleRoutesList)},
		{namePrefsGet, http.MethodGet, "/dashboard/website/preferences", adminHandler(handlePreferencesGet)},
		{namePrefsPost, http.MethodPost, "/dashboard/website/preferences", adminHandler(handlePreferencesPost)},
		{nameRoutesCreateGet, http.MethodGet, "/dashboard/website/create", adminHandler(handleRouteCreateGet)},
		{nameRoutesCreatePost, http.MethodPost, "/dashboard/website/create", adminHandler(handleRouteCreatePost)},
		{nameRoutesDetail, http.MethodGet, "/dashboard/website/{id}", adminHandler(handleRouteDetail)},
		{nameRoutesEditGet, http.MethodGet, "/dashboard/website/{id}/edit", adminHandler(handleRouteEditGet)},
		{nameRoutesEditPost, http.MethodPost, "/dashboard/website/{id}/edit", adminHandler(handleRouteEditPost)},
		{nameRoutesDeleteGet, http.MethodGet, "/dashboard/website/{id}/delete", adminHandler(handleRouteDeleteGet)},
		{nameRoutesDeletePost, http.MethodPost, "/dashboard/website/{id}/delete", adminHandler(handleRouteDeletePost)},
		{nameBuilder, http.MethodGet, "/dashboard/website/{id}/builder", adminHandler(handleBuilderPage)},
		{nameBuilderProjectLoad, http.MethodGet, "/dashboard/website/{id}/builder/project", adminHandler(handleBuilderProjectLoad)},
		{nameBuilderProjectStore, http.MethodPost, "/dashboard/website/{id}/builder/project", adminHandler(handleBuilderProjectStore)},
		{nameBuilderThemeStore, http.MethodPost, "/dashboard/website/{id}/builder/theme", adminHandler(handleBuilderThemeStore)},
		{nameBuilderAssetsUpload, http.MethodPost, "/dashboard/website/builder/assets", adminHandler(handleBuilderAssetsUpload)},
	}

	for _, m := range mounts {
		if _, err := httplib.Mount(app, routeOwner, m.name, m.method, m.path, m.handler); err != nil {
			return err
		}
		if m.method == http.MethodGet || m.method == httplib.MethodQuery {
			if _, err := httplib.Mount(app, routeOwner, m.name+"_partial", m.method, httplib.PartialPath(m.path), m.handler); err != nil {
				return err
			}
		}
		if m.method == http.MethodGet {
			if _, err := httplib.Mount(app, routeOwner, m.name+"_nav", m.method, httplib.NavPath(m.path), m.handler); err != nil {
				return err
			}
		}
	}
	return nil
}
