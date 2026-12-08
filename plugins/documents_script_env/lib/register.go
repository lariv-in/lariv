package lib

import "github.com/lariv-in/lariv/core"

// RegisterPhase installs document bindings in script_env and llm_assistant.
type RegisterPhase struct{}

func (RegisterPhase) Begin(app *core.App) error {
	return Install(app)
}

func (RegisterPhase) End(app *core.App) error {
	return nil
}
