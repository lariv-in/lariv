package lib

import (
	"github.com/lariv-in/lariv/core"
)

// ProvidePhase initializes the finance_transacting_parties extension maps on core.App.
type ProvidePhase struct{}

// Begin seeds the journal_sections and sidebar_items maps via SeedExtensions.
func (ProvidePhase) Begin(app *core.App) error {
	SeedExtensions(app)
	return nil
}

// End removes the top-level finance_transacting_parties entry from the bus during teardown.
func (ProvidePhase) End(app *core.App) error {
	delete(*app, "finance_transacting_parties")
	return nil
}
