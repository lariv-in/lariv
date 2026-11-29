package main

import (
	"github.com/lariv-in/lariv/core"
	hr "github.com/lariv-in/lariv/plugins/hr/lib"
)

type ProvidePhase struct{}

func (ProvidePhase) Begin(app *core.App) error {
	hr.SeedExtensions(app)
	return nil
}

func (ProvidePhase) End(app *core.App) error {
	delete(*app, "hr")
	return nil
}
