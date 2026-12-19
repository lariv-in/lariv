package lib

import (
	"github.com/lariv-in/lariv/core"
)

// RegisterPhase runs Install during the application's Register stage.
type RegisterPhase struct{}

// Begin installs HTML fragments, routes, the party_chrome service, and the
// Accounting sidebar entry onto app.
func (RegisterPhase) Begin(app *core.App) error { return Install(app) }

// End is a no-op because RegisterPhase acquires no resources requiring teardown.
func (RegisterPhase) End(app *core.App) error { return nil }
