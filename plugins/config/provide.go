package main

import "github.com/lariv-in/lariv/core"

type ProvideConfig struct{}

func (ProvideConfig) Begin(app *core.App) error {
	config_map := make(map[string]any)
	(*app)["config"] = &config_map
	return nil
}

func (ProvideConfig) End(app *core.App) error {
	delete(*app, "config")
	return nil
}
