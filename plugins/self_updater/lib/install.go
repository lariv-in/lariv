package lib

import "github.com/lariv-in/lariv/core"

// Install registers the config slot and the update route.
func Install(app *core.App) error {
	app.SetItem(&Config{}, "config", busNamespace)
	return mountRoutes(app)
}
