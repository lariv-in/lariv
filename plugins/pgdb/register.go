package main

import (
	"github.com/lariv-in/lariv/core"
)

type RegisterPgDBConfigPhase struct{}

type PgDBConfig struct {
	DSN string
}

func (RegisterPgDBConfigPhase) Begin(app *core.App) error {
	app.SetItem(&PgDBConfig{}, "config", "pgdb")
	return nil
}

func (RegisterPgDBConfigPhase) End(app *core.App) error {
	return nil
}
