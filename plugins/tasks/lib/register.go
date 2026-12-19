package lib

import (
	"github.com/lariv-in/lariv/core"
)

// RegisterPhase installs tasks models, migrations, fragments, routes, push hooks, and the periodic worker.
type RegisterPhase struct{}

// Begin delegates to Install to register all lariv.tasks components on app.
func (RegisterPhase) Begin(app *core.App) error {
	return Install(app)
}

// End is a no-op; the periodic worker goroutine runs for the lifetime of the server process.
func (RegisterPhase) End(app *core.App) error {
	return nil
}
