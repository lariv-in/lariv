package main

import (
	"github.com/lariv-in/lariv/core"
	transactingPartyScriptEnv "github.com/lariv-in/lariv/plugins/transacting_party_script_env/lib"
)

type RegisterPhase struct{}

func (RegisterPhase) Begin(app *core.App) error {
	return transactingPartyScriptEnv.Install(app)
}

func (RegisterPhase) End(app *core.App) error {
	return nil
}
