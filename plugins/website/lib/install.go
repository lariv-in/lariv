package lib

import (
	"github.com/lariv-in/lariv/core"
	dashboard "github.com/lariv-in/lariv/plugins/dashboard/lib"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
)

// Install registers website configuration defaults, bus caches, models, schema migrations,
// UI components, filesystem change listeners, HTTP routes, launchpad tile, and HTML fragments.
func Install(app *core.App) error {
	app.SetItem(defaultWebsiteConfig(), "config", "website")
	SetAllowedRoles(app, []string{usersLib.RoleAdmin})
	app.SetItem(NewRouteCache(app), busNamespace, busRouteCache)

	installModel(app)
	installServices(app)
	installFSChangeHook(app)

	if err := installMigration(app); err != nil {
		return err
	}
	if err := installRoutes(app); err != nil {
		return err
	}
	if err := installTile(app); err != nil {
		return err
	}
	return installFragments(app)
}

func installTile(app *core.App) error {
	key, err := httplib.Key(app, routeOwner, nameRoutesList)
	if err != nil {
		return err
	}
	tile := dashboard.AppTile{
		Key:         pluginOwner,
		VerboseName: "Website",
		Route:       key,
		Icon:        "world",
		Type:        dashboard.PluginTypeApp,
		Roles:       []string{usersLib.RoleAdmin},
	}
	app.SetItem(tile, "dashboard", "apps", tile.Key)
	return nil
}
