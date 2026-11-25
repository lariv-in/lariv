package lib

import (
	"github.com/lariv-in/lariv/core"
	dashboard "github.com/lariv-in/lariv/plugins/dashboard/lib"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
)

// installAppTile lists the users app on the dashboard launchpad. The tile is
// written under the dashboard's bus namespace. It runs after installRoutes.
func installAppTile(app *core.App) error {
	key, err := httplib.Key(app, routeOwner, nameList)
	if err != nil {
		return err
	}
	app.SetItem(dashboard.AppTile{
		Key:         "lariv.users",
		VerboseName: "Users",
		Route:       key,
		Icon:        "users",
		Type:        dashboard.PluginTypeApp,
	}, "dashboard", "apps", "lariv.users")
	return nil
}
