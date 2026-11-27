package lib

import (
	"github.com/lariv-in/lariv/core"
	dashboard "github.com/lariv-in/lariv/plugins/dashboard/lib"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
)

// Install registers the logging model, session hook, schema migration, post-migration
// trigger hook, routes, dashboard tile, and HTML fragments.
func Install(app *core.App) error {
	SetAllowedRoles(app, []string{usersLib.RoleAdmin})
	installModel(app)
	if err := installSessionHook(app); err != nil {
		return err
	}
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
	key, err := httplib.Key(app, routeOwner, nameList)
	if err != nil {
		return err
	}
	tile := dashboard.AppTile{
		Key:         "lariv.logging",
		VerboseName: "Logs",
		Route:       key,
		Icon:        "file-description",
		Type:        dashboard.PluginTypeApp,
		Roles:       []string{usersLib.RoleAdmin},
	}
	app.SetItem(tile, "dashboard", "apps", tile.Key)
	return nil
}
