package main

import (
	"github.com/lariv-in/lariv/core"
	lib "github.com/lariv-in/lariv/plugins/finance_purchases/lib"
)

type ProvidePhase struct{}

func (ProvidePhase) Begin(app *core.App) error {
	lib.SeedExtensions(app)
	return nil
}

func (ProvidePhase) End(app *core.App) error {
	app.PopItem("finance_purchases")
	return nil
}
