package lib

import (
	"errors"

	"github.com/lariv-in/lariv/core"
	dashboard "github.com/lariv-in/lariv/plugins/dashboard/lib"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
)

// Install registers CRM models, migrations, bus services, fragments, routes, and dashboard tile.
func Install(app *core.App) error {
	if app == nil {
		return errors.New("app is nil")
	}
	if err := installModels(app); err != nil {
		return err
	}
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
	key, err := httplib.Key(app, routeOwner, nameLeadsList)
	if err != nil {
		return err
	}
	app.SetItem(dashboard.AppTile{
		Key:         "lariv.crm",
		VerboseName: "CRM",
		Route:       key,
		Icon:        "briefcase",
		Type:        dashboard.PluginTypeApp,
	}, "dashboard", "apps", "lariv.crm")
	return nil
}
