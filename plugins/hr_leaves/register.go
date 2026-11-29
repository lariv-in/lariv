package main

import (
	"github.com/lariv-in/lariv/core"
	hr_leaves "github.com/lariv-in/lariv/plugins/hr_leaves/lib"
)

type RegisterPhase struct{}

func (RegisterPhase) Begin(app *core.App) error {
	return hr_leaves.Install(app)
}

func (RegisterPhase) End(app *core.App) error {
	return nil
}
