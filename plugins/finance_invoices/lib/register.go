package lib

import (
	"github.com/lariv-in/lariv/core"
)

// RegisterPhase installs models, migrations, services, fragments, routes, and
// cross-plugin accounting hooks during the Register stage.
type RegisterPhase struct{}

// Begin delegates registration to Install.
func (RegisterPhase) Begin(app *core.App) error { return Install(app) }

// End performs no teardown work.
func (RegisterPhase) End(app *core.App) error { return nil }
