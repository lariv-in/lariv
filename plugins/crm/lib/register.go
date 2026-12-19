package lib

import (
	"github.com/lariv-in/lariv/core"
)

// RegisterPhase installs CRM models, migrations, services, fragments, routes, and the dashboard tile.
type RegisterPhase struct{}

// Begin delegates registration to Install.
func (RegisterPhase) Begin(app *core.App) error {
	return Install(app)
}

// End is a no-op; CRM holds no background resources requiring shutdown.
func (RegisterPhase) End(app *core.App) error {
	return nil
}
