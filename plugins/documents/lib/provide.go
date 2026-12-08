package lib

import "github.com/lariv-in/lariv/core"

// ProvidePhase initializes the documents bus namespace.
type ProvidePhase struct{}

func (ProvidePhase) Begin(app *core.App) error {
	return nil
}

func (ProvidePhase) End(app *core.App) error {
	return nil
}
