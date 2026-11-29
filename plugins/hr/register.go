package main

import (
	"github.com/lariv-in/lariv/core"
	hr "github.com/lariv-in/lariv/plugins/hr/lib"
)

type RegisterPhase struct{}

func (RegisterPhase) Begin(app *core.App) error {
	return hr.Install(app)
}

func (RegisterPhase) End(app *core.App) error {
	return nil
}
