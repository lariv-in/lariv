package lib

import (
	"github.com/lariv-in/lariv/core"
)

// ProvidePhase seeds the finance_purchases extension maps on the app bus.
type ProvidePhase struct{}

// Begin initializes finance_purchases extension registries via SeedExtensions.
func (ProvidePhase) Begin(app *core.App) error {
	SeedExtensions(app)
	return nil
}

// End removes the top-level finance_purchases bus namespace on teardown.
func (ProvidePhase) End(app *core.App) error {
	delete(*app, "finance_purchases")
	return nil
}
