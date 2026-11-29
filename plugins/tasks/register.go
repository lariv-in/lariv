package main

import (
	"github.com/lariv-in/lariv/core"
	"github.com/lariv-in/lariv/plugins/tasks/lib"
)

// RegisterPhase installs tasks models, routes, chrome, and the periodic worker.
type RegisterPhase struct{}

func (RegisterPhase) Begin(app *core.App) error {
	return lib.Install(app)
}

func (RegisterPhase) End(app *core.App) error {
	return nil
}
