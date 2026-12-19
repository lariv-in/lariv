package lib

import (
	"github.com/lariv-in/lariv/core"
)

// RegisterPhase installs the PWA plugin routes, head/topbar chrome, config defaults, and services.
type RegisterPhase struct{}

// Begin delegates to Install.
func (RegisterPhase) Begin(app *core.App) error {
	return Install(app)
}

// End is a no-op; bus cleanup runs in ProvidePwaPhase.End.
func (RegisterPhase) End(app *core.App) error {
	return nil
}
