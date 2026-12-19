package lib

import (
	"github.com/lariv-in/lariv/core"
)

// ProvideMigrationPhase initializes the ("migrations") registry and
// ("migration", "after") hook map on the App bus.
type ProvideMigrationPhase struct{}

// Begin allocates an empty *Registry at ("migrations") and an empty
// *map[string]any at ("migration", "after").
func (ProvideMigrationPhase) Begin(app *core.App) error {
	app.SetItem(&Registry{}, "migrations")
	app.SetItem(&map[string]any{}, BusNamespace, AfterHooksKey)
	return nil
}

// End deletes the ("migration") namespace from the App bus.
// ("migrations") is normally already popped by RunMigrationsPhase.Begin.
func (ProvideMigrationPhase) End(app *core.App) error {
	delete(*app, BusNamespace)
	return nil
}
