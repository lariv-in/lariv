package lib

import (
	"net/http"

	"github.com/lariv-in/lariv/core"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
)

// routeOwner is the bus namespace under which lariv_typst mounts its routes.
const routeOwner = "lariv_typst"

// nameAsset is the bus name of the route that serves the embedded files.
const nameAsset = "asset"

// RegisterRoutes mounts GET /typst/{file...} for the embedded WASM and fonts. The raw path appears
// only here. Asset URLs resolve through httplib.Path under routeOwner.
func RegisterRoutes(app *core.App) error {
	if _, err := ensureAppAssets(app); err != nil {
		return err
	}
	_, err := httplib.Mount(app, routeOwner, nameAsset, http.MethodGet, "/typst/{file...}", func(a *core.App) (http.Handler, error) {
		return AssetHandlerFor(a)
	})
	return err
}
