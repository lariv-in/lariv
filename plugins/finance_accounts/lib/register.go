package lib

import (
	"github.com/lariv-in/lariv/core"
)

// RegisterPhase installs finance_accounts models, migrations, services,
// HTML fragments, guarded HTTP routes, base extensions, and dashboard tile.
type RegisterPhase struct{}

// Begin delegates plugin installation to Install.
func (RegisterPhase) Begin(app *core.App) error {
	return Install(app)
}

// End is a no-op for RegisterPhase.
func (RegisterPhase) End(app *core.App) error {
	return nil
}
