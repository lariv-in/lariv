package main

import (
	"github.com/lariv-in/lariv/core"
	lib "github.com/lariv-in/lariv/plugins/inventory/lib"
)

type ProvidePhase struct{}

func (ProvidePhase) Begin(app *core.App) error {
	return lib.RegisterComponents(app)
}

func (ProvidePhase) End(app *core.App) error {
	delete(*app, "inventory")
	return nil
}
