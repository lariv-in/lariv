package lib

import (
	"github.com/lariv-in/lariv/core"
)

type ProvidePhase struct{}

func (ProvidePhase) Begin(app *core.App) error {
	SeedExtensions(app)
	return RegisterComponents(app)
}

func (ProvidePhase) End(app *core.App) error {
	delete(*app, "llm_assistant")
	return nil
}
