package main

import (
	"github.com/lariv-in/lariv/core"
	migration "github.com/lariv-in/lariv/plugins/migration/lib"
)

type ProvideMigrationPhase struct{}

func (ProvideMigrationPhase) Begin(app *core.App) error {
	app.SetItem(&migration.Registry{}, "migrations")
	app.SetItem(&map[string]any{}, migration.BusNamespace, migration.AfterHooksKey)
	return nil
}

func (ProvideMigrationPhase) End(app *core.App) error {
	delete(*app, migration.BusNamespace)
	return nil
}
