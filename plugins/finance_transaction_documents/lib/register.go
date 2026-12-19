package lib

import "github.com/lariv-in/lariv/core"

// RegisterPhase installs migrations, models, addons, and Lua defaults patches.
type RegisterPhase struct{}

// Begin invokes Install to register migrations, models, addons, and Lua patches.
func (RegisterPhase) Begin(app *core.App) error {
	return Install(app)
}

// End performs no teardown for the register phase.
func (RegisterPhase) End(app *core.App) error {
	return nil
}
