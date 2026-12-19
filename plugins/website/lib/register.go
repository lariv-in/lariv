package lib

import (
	"github.com/lariv-in/lariv/core"
)

// RegisterPhase installs the website plugin's config defaults, cache, models,
// services, filesystem invalidation hook, migration, routes, launchpad tile, and fragments.
type RegisterPhase struct{}

// Begin delegates plugin installation to Install.
func (RegisterPhase) Begin(app *core.App) error {
	return Install(app)
}

// End is a no-op; ProvideWebsitePhase.End clears the website bus namespace.
func (RegisterPhase) End(app *core.App) error {
	return nil
}
