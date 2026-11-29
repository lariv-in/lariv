package main

import (
	"github.com/lariv-in/lariv/core"
	hr_overtime "github.com/lariv-in/lariv/plugins/hr_overtime/lib"
)

type RegisterPhase struct{}

func (RegisterPhase) Begin(app *core.App) error {
	return hr_overtime.Install(app)
}

func (RegisterPhase) End(app *core.App) error {
	return nil
}
