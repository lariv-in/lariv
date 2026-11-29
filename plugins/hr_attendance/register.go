package main

import (
	"github.com/lariv-in/lariv/core"
	hr_attendance "github.com/lariv-in/lariv/plugins/hr_attendance/lib"
)

type RegisterPhase struct{}

func (RegisterPhase) Begin(app *core.App) error {
	return hr_attendance.Install(app)
}

func (RegisterPhase) End(app *core.App) error {
	return nil
}
