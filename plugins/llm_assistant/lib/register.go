package lib

import (
	"github.com/lariv-in/lariv/core"
)

// RegisterPhase installs models, tools, script bindings, migrations, routes,
// dashboard tile, topbar button, and HTML fragments.
type RegisterPhase struct{}

// Begin delegates to Install to register all plugin services and endpoints.
func (RegisterPhase) Begin(app *core.App) error {
	return Install(app)
}

// End is a no-op; runtime resources are cleaned up during ProvidePhase.End.
func (RegisterPhase) End(app *core.App) error {
	return nil
}
