package lib

import (
	"net/http"

	"github.com/lariv-in/lariv/core"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
)

const routeOwner = "pwa"

const (
	nameManifest      = "manifest"
	nameFavicon       = "favicon"
	nameServiceWorker = "service_worker"
	nameSWModule      = "sw_module"
	nameOffline       = "offline"
	nameAssetLinks    = "asset_links"
	nameStaticRoot    = "static_root"
	nameStaticFiles   = "static_files"
)

type routeSpec struct {
	name    string
	method  string
	path    string
	handler func(*core.App) http.Handler
}

func routeSpecs() []routeSpec {
	return []routeSpec{
		{
			name:    nameManifest,
			method:  http.MethodGet,
			path:    "/app.webmanifest",
			handler: manifestHandler,
		},
		{
			name:    nameFavicon,
			method:  http.MethodGet,
			path:    "/favicon.ico",
			handler: faviconHandler,
		},
		{
			name:    nameServiceWorker,
			method:  http.MethodGet,
			path:    "/serviceworker.js",
			handler: serviceWorkerHandler,
		},
		{
			name:    nameSWModule,
			method:  http.MethodGet,
			path:    "/sw/{path...}",
			handler: serviceWorkerModuleHandler,
		},
		{
			name:    nameOffline,
			method:  http.MethodGet,
			path:    "/offline",
			handler: offlineHandler,
		},
		{
			name:    nameAssetLinks,
			method:  http.MethodGet,
			path:    "/.well-known/assetlinks.json",
			handler: assetLinksHandler,
		},
		{
			name:    nameStaticRoot,
			method:  http.MethodGet,
			path:    "/static/pwa",
			handler: staticPwaHandler,
		},
		{
			name:    nameStaticFiles,
			method:  http.MethodGet,
			path:    "/static/pwa/{path...}",
			handler: staticPwaHandler,
		},
	}
}

func mountRoutes(app *core.App) error {
	for _, spec := range routeSpecs() {
		s := spec
		if _, err := httplib.Mount(app, routeOwner, s.name, s.method, s.path, func(a *core.App) (http.Handler, error) {
			return s.handler(a), nil
		}); err != nil {
			return err
		}
	}
	return nil
}
