package main

import (
	"github.com/lariv-in/lariv/core"
	filesystem "github.com/lariv-in/lariv/plugins/filesystem/lib"
)

type RegisterPhase struct{}

func (RegisterPhase) Begin(app *core.App) error {
	return filesystem.Install(app)
}

func (RegisterPhase) End(app *core.App) error {
	return nil
}
