package lib

import (
	"github.com/lariv-in/lariv/core"
)

// The pwa plugin reads and publishes these keys on core.App.
//
// Consumed:
//
//	config.pwa          *PwaConfigSet pointer populated by lariv.config from [pwa] in config.toml.
//	routes              route registry, set by lariv.http_server.
//	html_frags          HTML fragment registry, set by lariv.http_server (used for chrome & offlineViewName fallback).
//	web_components      custom element registry, set by lariv.web_components.
//	topbar_buttons      topbar button registry, set by lariv.web_components.
//	head_nodes          full-page <head> contributor registry, set by lariv.web_components.
//	pwa.sw_modules      *map[string]any of ServiceWorkerModule entries registered under /sw/*.js.
//	pwa.offline_views   *map[string]any of custom http.Handler (or func(http.ResponseWriter, *http.Request))
//	                    entries keyed by offlineViewName.
//
// Published:
//
//	config.pwa                        *PwaConfigSet defaults for [pwa].
//	routes                            /app.webmanifest, /favicon.ico, /serviceworker.js, /sw/{path...},
//	                                  /offline, /.well-known/assetlinks.json, /static/pwa, /static/pwa/{path...}.
//	html_frags                        "lariv.pwa.head", "lariv.pwa.install_button".
//	web_components["lariv-pwa-install"] install button custom element.
//	topbar_buttons["pwa.install"]     hidden install button in the topbar.
//	head_nodes["pwa.head"]            viewport, manifest, favicon, Apple tags, and SW/install-prompt boot script.
//	pwa.sw_modules                    seeded map with default "/sw/pwa.js" caching/offline module.
//	pwa.offline_views                 seeded map for custom offline handlers.
//	pwa.config_holder                 *configHolder lazy config sanitizer.
//	pwa.services.manifest_path        func(string) string resolving manifest href for a request path.
//	pwa.services.favicon_path         func(string) string resolving favicon href for a request path.
//	pwa.services.apple_head           func(string) string resolving Apple iOS <head> tags for a request path.
//	pwa.services.pwa_head             func(string) string resolving combined favicon/manifest/Apple <head> HTML.
//	pwa.services.document_title       func(string) string resolving PWA_APP_NAME for a request path.
//	pwa.services.sw_scope             func(string) string resolving SW registration scope for a request path.
//	pwa.services.register_sw          func(path, source string, order int) error registering a /sw/*.js module.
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
