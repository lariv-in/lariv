package lib

import "github.com/lariv-in/lariv/core"

// Install registers the preferences table migration, the dashboard tile, the routes,
// the html fragments, and the users login link.
func Install(app *core.App) error {
	if err := installMigration(app); err != nil {
		return err
	}
	if err := installRoutes(app); err != nil {
		return err
	}
	if err := installTile(app); err != nil {
		return err
	}
	if err := installFragments(app); err != nil {
		return err
	}
	return installLoginLink(app)
}
