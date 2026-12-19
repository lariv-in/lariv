package lib

import (
	"github.com/lariv-in/lariv/core"
)

// RegisterPhase adds the permission button to the topbar.
type RegisterPhase struct{}

// Begin registers the button HTML fragment and pins it to the topbar.
func (RegisterPhase) Begin(app *core.App) error {
	return Install(app)
}

// End is a no-op; the fragment and topbar button remain registered.
func (RegisterPhase) End(app *core.App) error {
	return nil
}
