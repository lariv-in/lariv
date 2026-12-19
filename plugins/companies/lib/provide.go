package lib

import (
	"github.com/lariv-in/lariv/core"
)

// ProvideCompaniesPhase seeds empty extension maps on the bus so downstream plugins
// can register after_create hooks during Register.
type ProvideCompaniesPhase struct{}

// Begin initializes companies.after_create on the app bus via SeedExtensions.
func (ProvideCompaniesPhase) Begin(app *core.App) error {
	SeedExtensions(app)
	return nil
}

// End removes the "companies" namespace from the app bus during teardown.
func (ProvideCompaniesPhase) End(app *core.App) error {
	delete(*app, "companies")
	return nil
}
