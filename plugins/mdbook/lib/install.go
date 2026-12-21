package lib

import (
	"github.com/lariv-in/lariv/core"
	dashboard "github.com/lariv-in/lariv/plugins/dashboard/lib"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
)

// Install registers mdbook migration, fragments, routes, CLI command, startup hook, and launchpad tile.
func Install(app *core.App) error {
	if err := installMigration(app); err != nil {
		return err
	}
	if err := installFragments(app); err != nil {
		return err
	}
	if err := installRoutes(app); err != nil {
		return err
	}
	if err := installCLI(app); err != nil {
		return err
	}
	installStartupHook(app)
	key, err := httplib.Key(app, routeOwner, namePrefsGet)
	if err != nil {
		return err
	}
	app.SetItem(dashboard.AppTile{
		Key:         "lariv.mdbook",
		VerboseName: "mdBook",
		Route:       key,
		Icon:        "book",
		Type:        dashboard.PluginTypeApp,
		Roles:       nil,
	}, "dashboard", "apps", "lariv.mdbook")
	return nil
}
