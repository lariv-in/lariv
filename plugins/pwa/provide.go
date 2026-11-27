package main

import (
	"github.com/lariv-in/lariv/core"
	pwalib "github.com/lariv-in/lariv/plugins/pwa/lib"
)

// ProvidePwaPhase seeds the PWA plugin's bus collections and registers its custom web components.
type ProvidePwaPhase struct{}

func (ProvidePwaPhase) Begin(app *core.App) error {
	pwalib.SeedExtensions(app)
	return pwalib.RegisterComponents(app)
}

func (ProvidePwaPhase) End(app *core.App) error {
	delete(*app, "pwa")
	return nil
}
