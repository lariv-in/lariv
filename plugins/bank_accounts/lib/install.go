package lib

import (
	"errors"

	"github.com/lariv-in/lariv/core"
	dashboard "github.com/lariv-in/lariv/plugins/dashboard/lib"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
)

// Install registers the bank account and IFSC directory models, migrations, bus services,
// fragments, role-gated routes (seeding AllowAccess with users.RoleAdmin), the serve-startup
// IFSC directory sync hook, and the dashboard tile.
func Install(app *core.App) error {
	if app == nil {
		return errors.New("app is nil")
	}
	installModels(app)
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
	installSync(app)
	return installAppTile(app)
}

func installAppTile(app *core.App) error {
	key, err := httplib.Key(app, routeOwner, nameList)
	if err != nil {
		return err
	}
	app.SetItem(dashboard.AppTile{
		Key:         "lariv.bank_accounts",
		VerboseName: "Bank Accounts",
		Route:       key,
		Icon:        "building-bank",
		Type:        dashboard.PluginTypeApp,
		Roles:       []string{usersLib.RoleAdmin},
	}, "dashboard", "apps", "lariv.bank_accounts")
	return nil
}
