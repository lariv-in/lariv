package main

import (
	"github.com/lariv-in/lariv/core"
	contacts "github.com/lariv-in/lariv/plugins/contacts/lib"
)

type RegisterPhase struct{}

func (RegisterPhase) Begin(app *core.App) error {
	return contacts.Install(app)
}

func (RegisterPhase) End(app *core.App) error {
	return nil
}
