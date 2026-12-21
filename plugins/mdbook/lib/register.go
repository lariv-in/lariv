package lib

import "github.com/lariv-in/lariv/core"

// RegisterPhase installs mdbook migration, routes, fragments, CLI command, startup hook, and tile.
type RegisterPhase struct{}

// Begin registers all mdbook artifacts on app.
func (RegisterPhase) Begin(app *core.App) error {
	return Install(app)
}

// End is a no-op.
func (RegisterPhase) End(*core.App) error {
	return nil
}
