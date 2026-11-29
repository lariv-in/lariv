package main

import (
	"github.com/lariv-in/lariv/core"
	bankaccounts "github.com/lariv-in/lariv/plugins/bank_accounts/lib"
)

type RegisterPhase struct{}

func (RegisterPhase) Begin(app *core.App) error {
	return bankaccounts.Install(app)
}

func (RegisterPhase) End(app *core.App) error {
	return nil
}
