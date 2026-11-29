package main

import (
	"github.com/lariv-in/lariv/core"
	transactingparty "github.com/lariv-in/lariv/plugins/transacting_party/lib"
)

type RegisterPhase struct{}

func (RegisterPhase) Begin(app *core.App) error {
	return transactingparty.Install(app)
}

func (RegisterPhase) End(app *core.App) error {
	return nil
}
