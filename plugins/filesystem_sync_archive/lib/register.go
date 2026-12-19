package lib

import (
	"github.com/lariv-in/lariv/core"
)

// RegisterPhase wires the plugin's progress hub, HTTP routes, sidebar item, and HTML fragments.
type RegisterPhase struct{}

// Begin delegates to Install.
func (RegisterPhase) Begin(app *core.App) error {
	return Install(app)
}

// End is a no-op; bus cleanup runs in ProvidePhase.End.
func (RegisterPhase) End(app *core.App) error {
	return nil
}
