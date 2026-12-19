package lib

import (
	"github.com/lariv-in/lariv/core"
)

// ProvidePhase initializes the finance_accounts bus extension maps before
// sibling finance plugins run their Register phases.
type ProvidePhase struct{}

// Begin seeds all finance_accounts extension maps on app.
func (ProvidePhase) Begin(app *core.App) error {
	SeedExtensions(app)
	return nil
}

// End removes any top-level "finance_accounts" bus entry after the Provide stage.
func (ProvidePhase) End(app *core.App) error {
	delete(*app, "finance_accounts")
	return nil
}
