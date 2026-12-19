package lib

import (
	"github.com/lariv-in/lariv/core"
)

// RegisterPhase runs Install during the application's Register stage.
type RegisterPhase struct{}

// Begin installs the finance_products model, migration, services, sidebar entry,
// preferences addon, dashboard tile, HTML fragments, and routes onto app.
func (RegisterPhase) Begin(app *core.App) error { return Install(app) }

// End is a no-op because RegisterPhase acquires no resources requiring teardown.
func (RegisterPhase) End(app *core.App) error { return nil }
