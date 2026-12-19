package lib

import (
	"errors"

	"github.com/lariv-in/lariv/core"
	dashboard "github.com/lariv-in/lariv/plugins/dashboard/lib"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
)

const appTileKey = "p_inventory"

// Install registers inventory pgdb models, schema migrations, HTML fragments,
// guarded HTTP routes, default admin-only allowlists (AllowView, AllowMutate),
// and the dashboard launcher tile at dashboard.apps.p_inventory.
func Install(app *core.App) error {
	if app == nil {
		return errors.New("app is nil")
	}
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
	if err := usersLib.SetAllowlist(app, allowView, []string{usersLib.RoleAdmin}); err != nil {
		return err
	}
	if err := usersLib.SetAllowlist(app, allowMutate, []string{usersLib.RoleAdmin}); err != nil {
		return err
	}
	app.SetItem(dashboard.AppTile{
		Key:         appTileKey,
		VerboseName: "Inventory",
		Route:       routeKey(app, nameStocks),
		Icon:        "cube",
		Type:        dashboard.PluginTypeApp,
		Roles:       []string{usersLib.RoleAdmin},
	}, "dashboard", "apps", appTileKey)
	return nil
}

func routeKey(app *core.App, name string) string {
	k, _ := httplib.Key(app, routeOwner, name)
	return k
}
