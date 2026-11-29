package main

import (
	"github.com/lariv-in/lariv/core"
	"github.com/lariv-in/lariv/plugins/notifications/lib"
)

// ProvidePhase registers the notifications permission button custom element.
type ProvidePhase struct{}

func (ProvidePhase) Begin(app *core.App) error {
	return lib.RegisterComponents(app)
}

func (ProvidePhase) End(app *core.App) error {
	return nil
}
