package lib

import (
	"github.com/lariv-in/lariv/core"
)

// RegisterPhase installs lariv.hr_holidays migrations, bus services, HTML fragments,
// HTTP routes, allowlists, sidebar items, and the dashboard addon tile.
type RegisterPhase struct{}

// Begin delegates plugin installation to Install.
func (RegisterPhase) Begin(app *core.App) error {
	return Install(app)
}

// End is a no-op.
func (RegisterPhase) End(app *core.App) error {
	return nil
}
