package lib

import (
	"github.com/lariv-in/lariv/core"
)

// RegisterPhase installs HR models, migrations, services, fragments, routes, allowlists, base extensions, and the dashboard tile.
type RegisterPhase struct{}

// Begin calls Install to wire the HR plugin into app.
func (RegisterPhase) Begin(app *core.App) error {
	return Install(app)
}

// End is a no-op; HR holds no phase-scoped resources to tear down.
func (RegisterPhase) End(app *core.App) error {
	return nil
}
