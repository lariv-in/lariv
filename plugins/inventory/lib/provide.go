package lib

import (
	"github.com/lariv-in/lariv/core"
)

// ProvidePhase runs during the Provide stage to register lariv.inventory's
// embedded web component.
type ProvidePhase struct{}

// Begin registers the lariv-input-movement-lines web component on app.
func (ProvidePhase) Begin(app *core.App) error {
	return RegisterComponents(app)
}

// End removes any top-level "inventory" bus entry on teardown.
func (ProvidePhase) End(app *core.App) error {
	delete(*app, "inventory")
	return nil
}
