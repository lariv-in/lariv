package lib

import (
	"github.com/lariv-in/lariv/core"
)

// RegisterPhase installs the lariv.hr_attendance web component, HTML fragments,
// HTTP routes, allowlists, sidebar/dashboard entries, and auto-timeout worker.
type RegisterPhase struct{}

// Begin delegates plugin installation to Install.
func (RegisterPhase) Begin(app *core.App) error {
	return Install(app)
}

// End is a no-op.
func (RegisterPhase) End(app *core.App) error {
	return nil
}
