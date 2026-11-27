package main

import (
	"github.com/lariv-in/lariv/core"
	"github.com/lariv-in/lariv/plugins/website_script_env/lib"
)

type RegisterPhase struct{}

func (RegisterPhase) Begin(app *core.App) error {
	return lib.Install(app)
}

func (RegisterPhase) End(app *core.App) error {
	return nil
}
