// Package lib implements the lariv.pwa plugin, providing W3C web app manifests,
// multi-scope PWA configuration, service worker module composition, offline
// fallbacks, favicons, Android assetlinks, static asset serving, Apple iOS
// <head> tags, and the <lariv-pwa-install> topbar button.
//
// Bus keys consumed:
//
//	config.pwa          *PwaConfigSet populated by lariv.config from [pwa] in config.toml
//	routes              *map[string]core.AppGetter[httplib.Route] (lariv.http_server)
//	html_frags          *map[string]httplib.HTMLFrag (lariv.http_server; chrome & offlineViewName fallback)
//	web_components      *map[string]webcomponents.Component (lariv.web_components)
//	topbar_buttons      *map[string]any (lariv.web_components)
//	head_nodes          *map[string]any (lariv.web_components)
//	pwa.sw_modules      *map[string]any of ServiceWorkerModule entries served under /sw/*.js
//	pwa.offline_views   *map[string]any of http.Handler or func(http.ResponseWriter, *http.Request)
//	                    entries keyed by offlineViewName
//
// Bus keys published or modified:
//
//	config.pwa                         *PwaConfigSet default seeded if absent during Register
//	routes                             /app.webmanifest, /favicon.ico, /serviceworker.js, /sw/{path...},
//	                                   /offline, /.well-known/assetlinks.json, /static/pwa, /static/pwa/{path...}
//	html_frags                         "lariv.pwa.head", "lariv.pwa.install_button"
//	web_components["lariv-pwa-install"] install button custom element (registered in Provide)
//	topbar_buttons["pwa.install"]      hidden install button in the topbar (Order: 50)
//	head_nodes["pwa.head"]             viewport, manifest, favicon, Apple tags, and SW/install boot script (Order: 10)
//	pwa.sw_modules                     seeded map with default "/sw/pwa.js" caching/offline module (Order: 0)
//	pwa.offline_views                  seeded map for custom offline handlers
//	pwa.config_holder                  *configHolder lazy config sanitizer
//	pwa.services.manifest_path         func(string) string resolving manifest href for a request path
//	pwa.services.favicon_path          func(string) string resolving favicon href for a request path
//	pwa.services.apple_head            func(string) string resolving Apple iOS <head> tags for a request path
//	pwa.services.pwa_head              func(string) string resolving combined favicon/manifest/Apple <head> HTML
//	pwa.services.document_title        func(string) string resolving PWA_APP_NAME for a request path
//	pwa.services.sw_scope              func(string) string resolving SW registration scope for a request path
//	pwa.services.register_sw           func(path, source string, order int) error registering a /sw/*.js module
package lib

import (
	"github.com/lariv-in/lariv/core"
)

const (
	busNamespace    = "pwa"
	busSWModules    = "sw_modules"
	busOfflineViews = "offline_views"
	busConfigHolder = "config_holder"
	busServices     = "services"
)

// SeedExtensions initializes the pwa plugin's bus extension collections during Provide.
func SeedExtensions(app *core.App) {
	if _, ok := app.GetItem[*map[string]any](busNamespace, busSWModules); !ok {
		app.SetItem(&map[string]any{}, busNamespace, busSWModules)
	}
	if _, ok := app.GetItem[*map[string]any](busNamespace, busOfflineViews); !ok {
		app.SetItem(&map[string]any{}, busNamespace, busOfflineViews)
	}
}

// publishServices exposes request-path-aware PWA helpers and SW registration under pwa.services.
func publishServices(app *core.App) {
	app.SetItem(func(reqPath string) string {
		set := currentConfigSet(app)
		return ManifestHref(app, set.Resolve(reqPath))
	}, busNamespace, busServices, "manifest_path")

	app.SetItem(func(reqPath string) string {
		set := currentConfigSet(app)
		return FaviconHref(app, set.Resolve(reqPath))
	}, busNamespace, busServices, "favicon_path")

	app.SetItem(func(reqPath string) string {
		set := currentConfigSet(app)
		return AppleHead(set.Resolve(reqPath))
	}, busNamespace, busServices, "apple_head")

	app.SetItem(func(reqPath string) string {
		return PWAHeadHTML(app, reqPath)
	}, busNamespace, busServices, "pwa_head")

	app.SetItem(func(reqPath string) string {
		set := currentConfigSet(app)
		return set.Resolve(reqPath).AppName
	}, busNamespace, busServices, "document_title")

	app.SetItem(func(reqPath string) string {
		set := currentConfigSet(app)
		return ResolveSWScope(set, reqPath)
	}, busNamespace, busServices, "sw_scope")

	app.SetItem(func(path, source string, order int) error {
		return RegisterServiceWorker(app, ServiceWorkerModule{
			Path:   path,
			Source: source,
			Order:  order,
		})
	}, busNamespace, busServices, "register_sw")
}
