package main

import (
	"github.com/lariv-in/lariv/core"
	companies "github.com/lariv-in/lariv/plugins/companies/lib"
)

type RegisterPhase struct{}

func (RegisterPhase) Begin(app *core.App) error {
	return companies.Install(app)
}

func (RegisterPhase) End(app *core.App) error {
	return nil
}
