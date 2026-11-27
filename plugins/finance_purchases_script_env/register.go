package main

import (
	"github.com/lariv-in/lariv/core"
	lib "github.com/lariv-in/lariv/plugins/finance_purchases_script_env/lib"
)

type RegisterPhase struct{}

func (RegisterPhase) Begin(app *core.App) error { return lib.Install(app) }
func (RegisterPhase) End(app *core.App) error   { return nil }
