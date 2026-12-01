package lib

import (
	"github.com/lariv-in/lariv/core"
)

// ProvidePhase registers the notifications permission button custom element.
type ProvidePhase struct{}

func (ProvidePhase) Begin(app *core.App) error {
	return RegisterComponents(app)
}

func (ProvidePhase) End(app *core.App) error {
	return nil
}
