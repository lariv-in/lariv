package lib

import (
	"github.com/lariv-in/lariv/core"
)

// RegisterPhase runs during the Register stage to install inventory models,
// migrations, HTML fragments, HTTP routes, allowlists, and the dashboard tile.
type RegisterPhase struct{}

// Begin delegates to Install to wire lariv.inventory onto app.
func (RegisterPhase) Begin(app *core.App) error { return Install(app) }

// End is a no-op because Register installs declarative registrations only.
func (RegisterPhase) End(app *core.App) error { return nil }
