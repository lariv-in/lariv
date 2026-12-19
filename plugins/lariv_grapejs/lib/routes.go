package lib

import (
	"net/http"

	"github.com/lariv-in/lariv/core"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
)

// routeOwner is the bus namespace under which lariv_grapejs mounts its routes.
const routeOwner = "lariv_grapejs"

// nameAsset is the bus name of the route that serves the embedded GrapesJS CSS and JS.
const nameAsset = "asset"

// RegisterRoutes mounts GET /grapejs/{file...} for embedded GrapesJS assets.
// The raw path appears only here; asset URLs resolve through httplib.Path.
func RegisterRoutes(app *core.App) error {
	_, err := httplib.Mount(app, routeOwner, nameAsset, http.MethodGet, "/grapejs/{file...}", func(*core.App) (http.Handler, error) {
		return AssetHandler()
	})
	return err
}
