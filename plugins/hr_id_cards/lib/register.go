package lib

import "github.com/lariv-in/lariv/core"

// ProvidePhase seeds the hr_id_cards bus keys on core.App so other plugins
// can register a custom default ID card template and assets.
type ProvidePhase struct{}

// Begin seeds the hr_id_cards default template and asset bus registries.
func (ProvidePhase) Begin(app *core.App) error {
	SeedBus(app)
	return nil
}

// End is a no-op because hr_id_cards retains its bus keys for downstream phases.
func (ProvidePhase) End(app *core.App) error {
	return nil
}

// RegisterPhase installs hr_id_cards migrations, web components, HTTP routes, and HR extension hooks.
type RegisterPhase struct{}

// Begin delegates plugin installation to Install.
func (RegisterPhase) Begin(app *core.App) error {
	return Install(app)
}

// End is a no-op.
func (RegisterPhase) End(app *core.App) error {
	return nil
}
