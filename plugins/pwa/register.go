package main

import (
	"github.com/lariv-in/lariv/core"
	pwalib "github.com/lariv-in/lariv/plugins/pwa/lib"
)

// RegisterPhase installs the PWA plugin routes, head/topbar chrome, config defaults, and services.
type RegisterPhase struct{}

func (RegisterPhase) Begin(app *core.App) error {
	return pwalib.Install(app)
}

func (RegisterPhase) End(app *core.App) error {
	return nil
}
