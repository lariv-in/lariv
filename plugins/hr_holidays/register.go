package main

import (
	"github.com/lariv-in/lariv/core"
	hr_holidays "github.com/lariv-in/lariv/plugins/hr_holidays/lib"
)

type RegisterPhase struct{}

func (RegisterPhase) Begin(app *core.App) error {
	return hr_holidays.Install(app)
}

func (RegisterPhase) End(app *core.App) error {
	return nil
}
