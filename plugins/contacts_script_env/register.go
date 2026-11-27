package main

import (
	"github.com/lariv-in/lariv/core"
	contactsScriptEnv "github.com/lariv-in/lariv/plugins/contacts_script_env/lib"
)

type RegisterPhase struct{}

func (RegisterPhase) Begin(app *core.App) error {
	return contactsScriptEnv.Install(app)
}

func (RegisterPhase) End(app *core.App) error {
	return nil
}
