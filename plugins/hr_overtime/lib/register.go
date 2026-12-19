package lib

import (
	"github.com/lariv-in/lariv/core"
)

// RegisterPhase runs Install during the core.App Register stage.
type RegisterPhase struct{}

// Begin installs migrations, HTML fragments, the HR preferences addon, the
// pending-overtime background detector hook, HTTP routes, allowlists, HR
// sidebar items, the employee overview link, and the dashboard tile on app.
func (RegisterPhase) Begin(app *core.App) error {
	return Install(app)
}

// End is a no-op; lariv.hr_overtime performs no shutdown work.
func (RegisterPhase) End(app *core.App) error {
	return nil
}
