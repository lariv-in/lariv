package lib

import (
	"github.com/lariv-in/lariv/core"
)

// RegisterPhase runs Install during the core.App Register stage.
type RegisterPhase struct{}

// Begin installs migrations, bus services, HTML fragments, HTTP routes,
// allowlists, HR sidebar items, the dashboard tile, and the hourly accrual
// worker on app.
func (RegisterPhase) Begin(app *core.App) error {
	return Install(app)
}

// End is a no-op; lariv.hr_leaves performs no shutdown work.
func (RegisterPhase) End(app *core.App) error {
	return nil
}
