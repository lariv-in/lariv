package main

import (
	"github.com/lariv-in/lariv/core"
)

// ProvideAppsPhase seeds the empty App tile catalog on the bus. Downstream apps
// add their tiles with app.SetItem(tile, "dashboard", "apps", tile.Key) in Register.
type ProvideAppsPhase struct{}

func (ProvideAppsPhase) Begin(app *core.App) error {
	app.SetItem(&map[string]any{}, "dashboard", "apps")
	return nil
}

func (ProvideAppsPhase) End(app *core.App) error {
	delete(*app, "dashboard")
	return nil
}
