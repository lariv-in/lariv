package lib

import (
	"github.com/lariv-in/lariv/core"
)

// RegisterPhase runs Install during the core Register lifecycle stage.
type RegisterPhase struct{}

// Begin installs the logging models, session hook, migrations, routes, tile, and fragments.
func (RegisterPhase) Begin(app *core.App) error {
	return Install(app)
}

// End is a no-op; registered resources are torn down by their owning plugins.
func (RegisterPhase) End(app *core.App) error {
	return nil
}
