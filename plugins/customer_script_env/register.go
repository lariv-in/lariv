package main

import (
	"github.com/lariv-in/lariv/core"
	customerScriptEnv "github.com/lariv-in/lariv/plugins/customer_script_env/lib"
)

type RegisterPhase struct{}

func (RegisterPhase) Begin(app *core.App) error {
	return customerScriptEnv.Install(app)
}

func (RegisterPhase) End(app *core.App) error {
	return nil
}
