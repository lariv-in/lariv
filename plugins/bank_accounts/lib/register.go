package lib

import (
	"github.com/lariv-in/lariv/core"
)

// RegisterPhase wires the lariv.bank_accounts plugin into core.App during the Register stage.
type RegisterPhase struct{}

// Begin installs the bank account and IFSC directory models, migrations, services,
// fragments, routes, allowlist, daily IFSC sync hook, and dashboard tile.
func (RegisterPhase) Begin(app *core.App) error {
	return Install(app)
}

// End performs no teardown work for lariv.bank_accounts.
func (RegisterPhase) End(app *core.App) error {
	return nil
}
