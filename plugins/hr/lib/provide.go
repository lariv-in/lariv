package lib

import (
	"github.com/lariv-in/lariv/core"
)

// ProvidePhase seeds the HR extension maps on core.App before Register runs.
type ProvidePhase struct{}

// Begin calls SeedExtensions to initialize the HR extension maps on app.
func (ProvidePhase) Begin(app *core.App) error {
	SeedExtensions(app)
	return nil
}

// End removes the top-level "hr" namespace from app.
func (ProvidePhase) End(app *core.App) error {
	delete(*app, "hr")
	return nil
}
