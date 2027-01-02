package lib

import "github.com/lariv-in/lariv/core"

// RegisterPhase runs Install during the core.App Register stage.
type RegisterPhase struct{}

// Begin installs migrations, services, HTML fragments, the custom salary
// structure web component, the HR preferences addon, the employee creation hook,
// HTTP routes, allowlists, HR sidebar entry, employee detail link, and dashboard tile.
func (RegisterPhase) Begin(app *core.App) error {
	return Install(app)
}

// End is a no-op; lariv.hr_salary performs no shutdown work.
func (RegisterPhase) End(app *core.App) error {
	return nil
}
