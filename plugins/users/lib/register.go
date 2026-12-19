package lib

import (
	"github.com/lariv-in/lariv/core"
)

// RegisterPhase installs the lariv.users plugin resources during the Register stage.
type RegisterPhase struct{}

// Begin delegates to Install to publish bus entries, models, roles, allowlists,
// detail links, migrations, routes, dashboard tile, fragments, and commands.
func (RegisterPhase) Begin(app *core.App) error {
	return Install(app)
}

// End is a no-op because lariv.users owns no external resources that require shutdown.
func (RegisterPhase) End(app *core.App) error {
	return nil
}
