package lib

import (
	"net/http"

	"github.com/lariv-in/lariv/core"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
)

// routeOwner is the bus namespace under which lariv_milkdown mounts its routes.
const routeOwner = "lariv_milkdown"

// nameAsset is the bus name of the route that serves the embedded CSS files.
const nameAsset = "asset"

// RegisterRoutes mounts GET /milkdown/{file...} for the embedded CSS assets. The raw path appears
// only here. Asset URLs resolve through httplib.Path under routeOwner.
func RegisterRoutes(app *core.App) error {
	if _, err := loadIndex(); err != nil {
		return err
	}
	handler, err := AssetHandler()
	if err != nil {
		return err
	}
	_, err = httplib.Mount(app, routeOwner, nameAsset, http.MethodGet, "/milkdown/{file...}", func(*core.App) (http.Handler, error) {
		return handler, nil
	})
	return err
}
