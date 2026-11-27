package main

import (
	"github.com/lariv-in/lariv/core"
	"github.com/lariv-in/lariv/plugins/llm_assistant/lib"
)

type ProvidePhase struct{}

func (ProvidePhase) Begin(app *core.App) error {
	lib.SeedExtensions(app)
	return lib.RegisterComponents(app)
}

func (ProvidePhase) End(app *core.App) error {
	delete(*app, "llm_assistant")
	return nil
}
