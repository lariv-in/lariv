package main

import (
	"github.com/lariv-in/lariv/core"
	lib "github.com/lariv-in/lariv/plugins/finance_transacting_parties/lib"
)

type ProvidePhase struct{}

func (ProvidePhase) Begin(app *core.App) error {
	lib.SeedExtensions(app)
	return nil
}

func (ProvidePhase) End(app *core.App) error {
	delete(*app, "finance_transacting_parties")
	return nil
}
