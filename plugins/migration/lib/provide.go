package lib

import (
	"github.com/lariv-in/lariv/core"
)

type ProvideMigrationPhase struct{}

func (ProvideMigrationPhase) Begin(app *core.App) error {
	app.SetItem(&Registry{}, "migrations")
	app.SetItem(&map[string]any{}, BusNamespace, AfterHooksKey)
	return nil
}

func (ProvideMigrationPhase) End(app *core.App) error {
	delete(*app, BusNamespace)
	return nil
}
