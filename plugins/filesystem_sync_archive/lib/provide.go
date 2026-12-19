package lib

import (
	"github.com/lariv-in/lariv/core"
)

// ProvidePhase registers embedded web components and removes the plugin bus namespace on shutdown.
type ProvidePhase struct{}

// Begin registers the lariv-zip-progress custom element via RegisterComponents.
// Callers must ensure the web_components registry is already seeded on app because
// GetPlugin declares no phase dependency on ProvideWebComponentsPhaseMeta for Provide.
func (ProvidePhase) Begin(app *core.App) error {
	return RegisterComponents(app)
}

// End removes the "filesystem_sync_archive" namespace (including the progress hub) from app.
func (ProvidePhase) End(app *core.App) error {
	delete(*app, "filesystem_sync_archive")
	return nil
}
