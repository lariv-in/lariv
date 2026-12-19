package lib

import (
	"github.com/lariv-in/lariv/core"
)

// RegisterPhase installs the plugin's HTML fragments, superuser-only routes,
// invoice detail sidebar item, and transition hook during the Register stage.
type RegisterPhase struct{}

// Begin delegates registration to Install.
func (RegisterPhase) Begin(app *core.App) error { return Install(app) }

// End performs no teardown work.
func (RegisterPhase) End(app *core.App) error { return nil }
