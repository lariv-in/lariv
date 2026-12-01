package lib

import "github.com/lariv-in/lariv/core"

// Install adds the location permission button to the topbar.
func Install(app *core.App) error {
	return installButton(app)
}
