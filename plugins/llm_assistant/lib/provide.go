package lib

import (
	"github.com/lariv-in/lariv/core"
)

// ProvidePhase seeds extension registries and registers plugin web components.
type ProvidePhase struct{}

// Begin seeds llm_assistant.tools on the app bus and
// registers embedded JavaScript custom elements.
func (ProvidePhase) Begin(app *core.App) error {
	SeedExtensions(app)
	return RegisterComponents(app)
}

// End removes the llm_assistant namespace from the app bus.
func (ProvidePhase) End(app *core.App) error {
	delete(*app, "llm_assistant")
	return nil
}
