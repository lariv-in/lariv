package lib

import (
	"github.com/lariv-in/lariv/core"
)

// RegisterPhase publishes the directory sync service on the app bus.
type RegisterPhase struct{}

// Begin calls Install to publish filesystem_sync.services.sync_directory.
func (RegisterPhase) Begin(app *core.App) error {
	return Install(app)
}

// End is a no-op; the published service remains on the app bus.
func (RegisterPhase) End(app *core.App) error {
	return nil
}
