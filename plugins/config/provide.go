package main

import (
	"github.com/lariv-in/lariv/core"
)

type ProvideConfigPhase struct{}

func (ProvideConfigPhase) Begin(app *core.App) error {
	config_map := make(map[string]any)
	(*app)["config"] = &config_map
	return nil
}

func (ProvideConfigPhase) End(app *core.App) error {
	delete(*app, "config")
	return nil
}
