package lib

import "github.com/lariv-in/lariv/core"

// Install registers the users config and auth keys, bus guards/services, user
// model, role catalog, allowlists, detail links, migration, HTTP routes, home
// route key, dashboard app tile, HTML fragments, and CLI commands on app.
func Install(app *core.App) error {
	installKeys(app)
	installBus(app)
	installModel(app)
	if err := InstallRoleCatalog(app); err != nil {
		return err
	}
	installAllowlists(app)
	if err := installDetailLinks(app); err != nil {
		return err
	}
	if err := installMigration(app); err != nil {
		return err
	}
	if err := installRoutes(app); err != nil {
		return err
	}
	if err := installHome(app); err != nil {
		return err
	}
	if err := installAppTile(app); err != nil {
		return err
	}
	if err := installFragments(app); err != nil {
		return err
	}
	return installCommands(app)
}
