package lib

import (
	"github.com/lariv-in/lariv/core"
)

// RegisterPhase installs models, migrations, services, fragments, routes, and
// finance_accounts/dashboard integrations.
type RegisterPhase struct{}

// Begin delegates to Install to register the plugin's runtime surface.
func (RegisterPhase) Begin(app *core.App) error { return Install(app) }

// End performs no teardown for the register phase.
func (RegisterPhase) End(app *core.App) error   { return nil }
