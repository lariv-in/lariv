package main

import (
	"github.com/lariv-in/lariv/core"
	migration "github.com/lariv-in/lariv/plugins/migration/lib"
)

type ProvideMigrationPhase struct{}

func (ProvideMigrationPhase) Begin(app *core.App) error {
	app.SetItem(&migration.Registry{}, "migrations")
	return nil
}

func (ProvideMigrationPhase) End(app *core.App) error {
	return nil
}
