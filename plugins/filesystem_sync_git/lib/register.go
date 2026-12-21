package lib

import "github.com/lariv-in/lariv/core"

// RegisterPhase installs git-sync schema, model, routes, fragments, sidebar item, and detail actions.
type RegisterPhase struct{}

// Begin registers all filesystem_sync_git artifacts on app.
func (RegisterPhase) Begin(app *core.App) error {
	return Install(app)
}

// End is a no-op.
func (RegisterPhase) End(*core.App) error {
	return nil
}
