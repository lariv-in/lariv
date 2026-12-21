package lib

import "github.com/lariv-in/lariv/core"

// Install registers the git-sync model, migration, fragments, routes, and filesystem extensions.
func Install(app *core.App) error {
	installModel(app)
	if err := installMigration(app); err != nil {
		return err
	}
	if err := installFragments(app); err != nil {
		return err
	}
	if err := installRoutes(app); err != nil {
		return err
	}
	installExtensions(app)
	return nil
}
