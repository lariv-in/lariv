package lib

import (
	"github.com/lariv-in/lariv/core"
)

// ProvideGrapeJSPhase seeds the GrapesJS registries on core.App and populates the built-in
// blocks, components, traits, and themes. Other plugins may register additional entries during
// their own Provide or Register phase before the builder reads them.
type ProvideGrapeJSPhase struct{}

func (ProvideGrapeJSPhase) Begin(app *core.App) error {
	SeedBus(app)
	return SeedDefaults(app)
}

func (ProvideGrapeJSPhase) End(app *core.App) error {
	delete(*app, BusNamespace)
	return nil
}
