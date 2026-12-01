package lib

import (
	"net/http"

	"github.com/lariv-in/lariv/core"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
)

const routeOwner = "self_updater"

const nameUpdate = "update"

func mountRoutes(app *core.App) error {
	_, err := httplib.Mount(app, routeOwner, nameUpdate, http.MethodPost, "/self_updater", func(a *core.App) (http.Handler, error) {
		return updateHandler(a), nil
	})
	return err
}
