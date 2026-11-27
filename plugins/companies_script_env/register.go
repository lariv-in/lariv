package main

import (
	"github.com/lariv-in/lariv/core"
	companiesScriptEnv "github.com/lariv-in/lariv/plugins/companies_script_env/lib"
)

type RegisterPhase struct{}

func (RegisterPhase) Begin(app *core.App) error {
	return companiesScriptEnv.Install(app)
}

func (RegisterPhase) End(app *core.App) error {
	return nil
}
