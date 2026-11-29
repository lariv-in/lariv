package main

import (
	"github.com/lariv-in/lariv/core"
	lib "github.com/lariv-in/lariv/plugins/todo/lib"
)

type ProvidePhase struct{}

func (ProvidePhase) Begin(app *core.App) error {
	return lib.RegisterComponents(app)
}

func (ProvidePhase) End(app *core.App) error {
	delete(*app, "todo")
	return nil
}
