package lib

import (
	"github.com/lariv-in/lariv/core"
)

// RegisterPhase installs the filesystem config defaults, lazy store holder, model,
// bus services, migrations, routes, launchpad tile, and HTML fragments.
type RegisterPhase struct{}

// Begin calls Install to wire the plugin onto app.
func (RegisterPhase) Begin(app *core.App) error {
	return Install(app)
}

// End is a no-op; ProvideFilesystemPhase.End cleans up the filesystem bus namespace.
func (RegisterPhase) End(app *core.App) error {
	return nil
}
