package lib

import (
	"github.com/lariv-in/lariv/core"
)

// RegisterCodemirrorPhase turns every language on the provider into a served module. It runs after
// all Provide phases, so languages that other plugins add in Provide are included.
type RegisterCodemirrorPhase struct{}

// Begin registers every language module in codemirror.languages and repins component versions.
func (RegisterCodemirrorPhase) Begin(app *core.App) error {
	return RegisterLanguages(app)
}

// End is a no-op because the registered language modules persist in lariv.web_components.
func (RegisterCodemirrorPhase) End(app *core.App) error {
	return nil
}
