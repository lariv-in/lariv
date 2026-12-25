package lib

import (
	"github.com/lariv-in/lariv/core"
)

// RegisterPhase wires the lariv.addresses plugin into core.App during the Register stage.
type RegisterPhase struct{}

// Begin installs the address and pin-code models, migrations, services,
// fragments, routes, allowlist, and dashboard tile.
func (RegisterPhase) Begin(app *core.App) error {
	return Install(app)
}

// End performs no teardown work for lariv.addresses.
func (RegisterPhase) End(app *core.App) error {
	return nil
}
