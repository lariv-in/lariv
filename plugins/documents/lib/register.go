package lib

import "github.com/lariv-in/lariv/core"

// RegisterPhase installs the documents models, services, migrations, web components,
// HTML fragments, routes, and dashboard tile.
type RegisterPhase struct{}

// Begin delegates to Install to register all documents components on app.
func (RegisterPhase) Begin(app *core.App) error {
	return Install(app)
}

// End is a no-op.
func (RegisterPhase) End(app *core.App) error {
	return nil
}
