package lib

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"log"
	"sort"
	"strings"

	"github.com/lariv-in/lariv/core"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
)

const defaultSWPath = "/sw/pwa.js"

//go:embed js/default_sw.js
var defaultSWJS string

// ServiceWorkerModule describes a JS module imported by /serviceworker.js and served at Path.
type ServiceWorkerModule struct {
	Path   string
	Source string
	Order  int
}

// IsModulePath validates that p is a clean module path under /sw/*.js.
func IsModulePath(p string) bool {
	if !strings.HasPrefix(p, "/sw/") || !strings.HasSuffix(p, ".js") || len(p) <= len("/sw/.js") {
		return false
	}
	return !strings.Contains(p, "..") && !strings.ContainsAny(p, "?#")
}

// RegisterServiceWorker adds mod to pwa.sw_modules. Invalid paths are rejected; duplicate paths
// keep the first registration (install order wins).
func RegisterServiceWorker(app *core.App, mod ServiceWorkerModule) error {
	if app == nil {
		return fmt.Errorf("pwa: app must not be nil")
	}
	if !IsModulePath(mod.Path) {
		log.Printf("pwa: service worker module path %q must start with /sw/ and end with .js; skipping", mod.Path)
		return fmt.Errorf("invalid service worker module path %q", mod.Path)
	}
	SeedExtensions(app)
	coll, _ := app.GetItem[*map[string]any](busNamespace, busSWModules)
	if _, exists := (*coll)[mod.Path]; exists {
		return nil
	}
	app.SetItem(mod, busNamespace, busSWModules, mod.Path)
	return nil
}

// RegisteredServiceWorkers returns registered SW modules sorted deterministically by (Order, Path).
func RegisteredServiceWorkers(app *core.App) []ServiceWorkerModule {
	if app == nil {
		return nil
	}
	coll, ok := app.GetItem[*map[string]any](busNamespace, busSWModules)
	if !ok || coll == nil {
		return nil
	}
	out := make([]ServiceWorkerModule, 0, len(*coll))
	for _, raw := range *coll {
		mod, ok := raw.(ServiceWorkerModule)
		if !ok {
			continue
		}
		out = append(out, mod)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Order != out[j].Order {
			return out[i].Order < out[j].Order
		}
		return out[i].Path < out[j].Path
	})
	return out
}

// swModuleImportPath prepends any relocation prefix found before "/sw/" on the sw_module route template.
func swModuleImportPath(app *core.App, modPath string) string {
	if app == nil {
		return modPath
	}
	tmpl, err := httplib.Template(app, routeOwner, nameSWModule)
	if err != nil {
		return modPath
	}
	if idx := strings.Index(tmpl, "/sw/"); idx > 0 {
		return tmpl[:idx] + modPath
	}
	return modPath
}

// EntryScript returns the ES module body for /serviceworker.js importing every registered module.
func EntryScript(app *core.App) string {
	mods := RegisteredServiceWorkers(app)
	var b strings.Builder
	for _, mod := range mods {
		b.WriteString(`import "`)
		b.WriteString(swModuleImportPath(app, mod.Path))
		b.WriteString("\";\n")
	}
	return b.String()
}

// LookupServiceWorker finds the JS source for a registered /sw/*.js module path.
// For defaultSWPath ("/sw/pwa.js"), it rewrites OFFLINE_BASE if the offline route was relocated.
func LookupServiceWorker(app *core.App, reqPath string) (string, bool) {
	if app == nil {
		return "", false
	}
	coll, ok := app.GetItem[*map[string]any](busNamespace, busSWModules)
	if !ok || coll == nil {
		return "", false
	}
	raw, exists := (*coll)[reqPath]
	if !exists {
		return "", false
	}
	mod, ok := raw.(ServiceWorkerModule)
	if !ok {
		return "", false
	}
	source := mod.Source
	if reqPath == defaultSWPath {
		offlinePath := offlineBasePath(app)
		if offlinePath != "/offline" {
			if encoded, err := json.Marshal(offlinePath); err == nil {
				source = strings.Replace(source, `const OFFLINE_BASE = "/offline";`, "const OFFLINE_BASE = "+string(encoded)+";", 1)
			}
		}
	}
	return source, true
}
