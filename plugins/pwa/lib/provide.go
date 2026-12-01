package lib

import (
	"github.com/lariv-in/lariv/core"
)

// ProvidePwaPhase seeds the PWA plugin's bus collections and registers its custom web components.
type ProvidePwaPhase struct{}

func (ProvidePwaPhase) Begin(app *core.App) error {
	SeedExtensions(app)
	return RegisterComponents(app)
}

func (ProvidePwaPhase) End(app *core.App) error {
	delete(*app, "pwa")
	return nil
}
