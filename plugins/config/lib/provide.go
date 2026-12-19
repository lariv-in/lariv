package lib

import (
	"github.com/lariv-in/lariv/core"
)

// ProvideConfigPhase initializes the shared ("config") registry on the App bus
// and removes it during teardown.
type ProvideConfigPhase struct{}

// Begin stores an empty *map[string]any at ("config").
func (ProvideConfigPhase) Begin(app *core.App) error {
	config_map := make(map[string]any)
	(*app)["config"] = &config_map
	return nil
}

// End deletes the ("config") entry from the App bus.
func (ProvideConfigPhase) End(app *core.App) error {
	delete(*app, "config")
	return nil
}
