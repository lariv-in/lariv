package lib

import (
	"github.com/lariv-in/lariv/core"
)

// RegisterPhase installs the dashboard routes, home pointer, web component, and HTML fragments.
type RegisterPhase struct{}

// Begin delegates to Install.
func (RegisterPhase) Begin(app *core.App) error {
	return Install(app)
}

// End is a no-op.
func (RegisterPhase) End(app *core.App) error {
	return nil
}
