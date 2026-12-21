package lib

import (
	"github.com/lariv-in/lariv/core"
	dashboard "github.com/lariv-in/lariv/plugins/dashboard/lib"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
)

// Install registers blog models, schema migration, fragments, routes, and launchpad tile.
func Install(app *core.App) error {
	installModels(app)
	if err := installMigration(app); err != nil {
		return err
	}
	if err := installFragments(app); err != nil {
		return err
	}
	if err := installRoutes(app); err != nil {
		return err
	}
	key, err := httplib.Key(app, routeOwner, namePostsList)
	if err != nil {
		return err
	}
	app.SetItem(dashboard.AppTile{
		Key:         "lariv.blog",
		VerboseName: "Blog",
		Route:       key,
		Icon:        "news",
		Type:        dashboard.PluginTypeApp,
		Roles:       nil,
	}, "dashboard", "apps", "lariv.blog")
	return nil
}
