package lib

import "github.com/lariv-in/lariv/core"

// ProvidePhase seeds the hr_id_cards bus keys on core.App so other plugins
// can register a custom default ID card template and assets.
type ProvidePhase struct{}

func (ProvidePhase) Begin(app *core.App) error {
	SeedBus(app)
	return nil
}

func (ProvidePhase) End(app *core.App) error {
	return nil
}

type RegisterPhase struct{}

func (RegisterPhase) Begin(app *core.App) error {
	return Install(app)
}

func (RegisterPhase) End(app *core.App) error {
	return nil
}
