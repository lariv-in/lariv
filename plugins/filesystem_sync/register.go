package main

import (
	"github.com/lariv-in/lariv/core"
	"github.com/lariv-in/lariv/plugins/filesystem_sync/lib"
)

type RegisterPhase struct{}

func (RegisterPhase) Begin(app *core.App) error {
	return lib.Install(app)
}

func (RegisterPhase) End(app *core.App) error {
	return nil
}
