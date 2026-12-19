package lib

import (
	"github.com/lariv-in/lariv/core"
)

// ProvidePhase registers the notifications permission button custom element.
type ProvidePhase struct{}

// Begin registers the lariv-notifications-button custom element on app.
func (ProvidePhase) Begin(app *core.App) error {
	return RegisterComponents(app)
}

// End is a no-op; the registered web component remains in the registry.
func (ProvidePhase) End(app *core.App) error {
	return nil
}
