package main

import (
	"github.com/lariv-in/lariv/core"
	"github.com/lariv-in/lariv/plugins/website/lib"
)

// ProvideWebsitePhase seeds the website extension maps on the bus and registers the
// plugin's web components. Other plugins can contribute template functions in their
// own Register phase.
type ProvideWebsitePhase struct{}

func (ProvideWebsitePhase) Begin(app *core.App) error {
	lib.SeedExtensions(app)
	return lib.RegisterComponents(app)
}

func (ProvideWebsitePhase) End(app *core.App) error {
	delete(*app, "website")
	return nil
}
