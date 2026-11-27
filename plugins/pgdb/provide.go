package main

import (
	"github.com/lariv-in/lariv/core"
	pgdblib "github.com/lariv-in/lariv/plugins/pgdb/lib"
)

type ProvidePgDBPhase struct{}

func (ProvidePgDBPhase) Begin(app *core.App) error {
	app.SetItem(&map[string]any{}, pgdblib.BusNamespace, pgdblib.PrepareConnKey)
	return nil
}

func (ProvidePgDBPhase) End(app *core.App) error {
	delete(*app, pgdblib.BusNamespace)
	return nil
}
