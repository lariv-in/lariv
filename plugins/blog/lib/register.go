package lib

import "github.com/lariv-in/lariv/core"

// RegisterPhase installs the blog schema migration, models, routes, fragments, allowlist, and tile.
type RegisterPhase struct{}

// Begin registers all blog artifacts on app.
func (RegisterPhase) Begin(app *core.App) error {
	return Install(app)
}

// End is a no-op.
func (RegisterPhase) End(*core.App) error {
	return nil
}
