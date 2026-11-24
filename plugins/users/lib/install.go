package lib

import "github.com/lariv-in/lariv/core"

// Install registers the user model, role catalog, routes, migration, and commands.
func Install(app *core.App) error {
	installKeys(app)
	installHome(app)
	installModel(app)
	if err := installCatalog(app); err != nil {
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
	if err := installFragments(app); err != nil {
		return err
	}
	return installCommands(app)
}
