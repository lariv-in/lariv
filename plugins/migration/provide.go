package main

import (
	"github.com/lariv-in/lariv/core"
	migration "github.com/lariv-in/lariv/plugins/migration/lib"
)

type ProvideMigrationPhase struct{}

func (ProvideMigrationPhase) Begin(app *core.App) error {
	app.SetItem(&map[string][]migration.Migration{}, "migrations")
	return nil
}

func (ProvideMigrationPhase) End(app *core.App) error {
	return nil
}
