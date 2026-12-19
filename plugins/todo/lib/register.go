package lib

import (
	"github.com/lariv-in/lariv/core"
)

// RegisterPhase installs the todo models, migration, hub, HTML fragments, routes, and dashboard tile.
type RegisterPhase struct{}

// Begin delegates to Install to register all todo resources on app.
func (RegisterPhase) Begin(app *core.App) error {
	return Install(app)
}

// End is a no-op because RegisterPhase owns no resources requiring teardown.
func (RegisterPhase) End(app *core.App) error {
	return nil
}
