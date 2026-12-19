package lib

import (
	"github.com/lariv-in/lariv/core"
)

// RegisterPhase wires the lariv.contacts plugin into core.App during the Register stage.
type RegisterPhase struct{}

// Begin installs the contacts model, migrations, services, fragments, routes, allowlist, and dashboard tile.
func (RegisterPhase) Begin(app *core.App) error {
	return Install(app)
}

// End performs no teardown work for lariv.contacts.
func (RegisterPhase) End(app *core.App) error {
	return nil
}
