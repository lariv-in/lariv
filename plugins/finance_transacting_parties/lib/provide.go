package lib

import (
	"github.com/lariv-in/lariv/core"
)

type ProvidePhase struct{}

func (ProvidePhase) Begin(app *core.App) error {
	SeedExtensions(app)
	return nil
}

func (ProvidePhase) End(app *core.App) error {
	delete(*app, "finance_transacting_parties")
	return nil
}
