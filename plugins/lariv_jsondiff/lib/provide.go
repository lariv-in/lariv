package lib

import (
	"github.com/lariv-in/lariv/core"
)

// ProvideJsonDiffPhase registers the lariv-json-diff web component.
type ProvideJsonDiffPhase struct{}

func (ProvideJsonDiffPhase) Begin(app *core.App) error {
	return RegisterComponents(app)
}

func (ProvideJsonDiffPhase) End(app *core.App) error {
	return nil
}
