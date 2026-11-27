package main

import (
	"github.com/lariv-in/lariv/core"
	companies "github.com/lariv-in/lariv/plugins/companies/lib"
)

// ProvideCompaniesPhase seeds empty extension maps on the bus so downstream plugins
// can register after_create hooks during Register.
type ProvideCompaniesPhase struct{}

func (ProvideCompaniesPhase) Begin(app *core.App) error {
	companies.SeedExtensions(app)
	return nil
}

func (ProvideCompaniesPhase) End(app *core.App) error {
	delete(*app, "companies")
	return nil
}
