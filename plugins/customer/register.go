package main

import (
	"github.com/lariv-in/lariv/core"
	customer "github.com/lariv-in/lariv/plugins/customer/lib"
)

type RegisterPhase struct{}

func (RegisterPhase) Begin(app *core.App) error {
	return customer.Install(app)
}

func (RegisterPhase) End(app *core.App) error {
	return nil
}
