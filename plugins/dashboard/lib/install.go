package lib

import (
	"github.com/lariv-in/lariv/core"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
)

// Install moves users' routes under the launchpad, points users at the launchpad, then registers the
// app grid component, routes, and HTML fragments. Dashboard depends on users, so users has already
// mounted its routes and its home key when this runs.
func Install(app *core.App) error {
	if err := httplib.RelocateOwner(app, "users", "/dashboard"); err != nil {
		return err
	}
	if err := installRoutes(app); err != nil {
		return err
	}
	if err := installHome(app); err != nil {
		return err
	}
	if err := installAppGrid(app); err != nil {
		return err
	}
	if err := installTopbarButton(app); err != nil {
		return err
	}
	return installFragments(app)
}

// installHome makes the launchpad the page users land on after login. Users resolves the stored
// route key through the routes map, so no path is written here.
func installHome(app *core.App) error {
	key, err := httplib.Key(app, routeOwner, nameLaunchpad)
	if err != nil {
		return err
	}
	app.SetItem(key, "users", "home")
	return nil
}
