package main

import (
	"github.com/lariv-in/lariv/core"
	grapejs "github.com/lariv-in/lariv/plugins/lariv_grapejs/lib"
)

// ProvideGrapeJSPhase seeds the GrapesJS registries on core.App and populates the built-in
// blocks, components, traits, and themes. Other plugins may register additional entries during
// their own Provide or Register phase before the builder reads them.
type ProvideGrapeJSPhase struct{}

func (ProvideGrapeJSPhase) Begin(app *core.App) error {
	grapejs.SeedBus(app)
	return grapejs.SeedDefaults(app)
}

func (ProvideGrapeJSPhase) End(app *core.App) error {
	delete(*app, grapejs.BusNamespace)
	return nil
}
