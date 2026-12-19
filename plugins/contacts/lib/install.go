package lib

import (
	"errors"

	"github.com/lariv-in/lariv/core"
	dashboard "github.com/lariv-in/lariv/plugins/dashboard/lib"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
)

// Install registers the contacts model, migrations, bus services, fragments,
// role-gated routes (seeding AllowAccess with users.RoleAdmin), and dashboard tile.
func Install(app *core.App) error {
	if app == nil {
		return errors.New("app is nil")
	}
	installModel(app)
	if err := installMigration(app); err != nil {
		return err
	}
	installServices(app)
	if err := installFragments(app); err != nil {
		return err
	}
	if err := installRoutes(app); err != nil {
		return err
	}
	return installAppTile(app)
}

func installAppTile(app *core.App) error {
	key, err := httplib.Key(app, routeOwner, nameList)
	if err != nil {
		return err
	}
	app.SetItem(dashboard.AppTile{
		Key:         "lariv.contacts",
		VerboseName: "Contacts",
		Route:       key,
		Icon:        "address-book",
		Type:        dashboard.PluginTypeApp,
		Roles:       []string{usersLib.RoleAdmin},
	}, "dashboard", "apps", "lariv.contacts")
	return nil
}
