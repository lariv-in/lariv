package lib

import (
	"github.com/lariv-in/lariv/core"
)

// ProvidePwaPhase seeds the PWA plugin's bus collections and registers its custom web components.
type ProvidePwaPhase struct{}

// Begin seeds pwa.sw_modules and pwa.offline_views and registers lariv-pwa-install.
// Callers must ensure the web_components registry is already seeded on app because
// GetPlugin declares no phase dependency on ProvideWebComponentsPhaseMeta for Provide.
func (ProvidePwaPhase) Begin(app *core.App) error {
	SeedExtensions(app)
	return RegisterComponents(app)
}

// End removes the "pwa" namespace (extension maps, config holder, and services) from app.
func (ProvidePwaPhase) End(app *core.App) error {
	delete(*app, "pwa")
	return nil
}
