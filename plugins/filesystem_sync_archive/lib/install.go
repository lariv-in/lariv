package lib

import "github.com/lariv-in/lariv/core"

// Install registers the progress hub, routes, fragments, and filesystem sidebar entry.
func Install(app *core.App) error {
	app.SetItem(newProgressHub(), busNamespace, busProgress)
	if err := installRoutes(app); err != nil {
		return err
	}
	installSidebar(app)
	return installFragments(app)
}
