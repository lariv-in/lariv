package main

import (
	"github.com/lariv-in/lariv/core"
	codemirror "github.com/lariv-in/lariv/plugins/lariv_codemirror/lib"
)

// RegisterCodemirrorPhase turns every language on the provider into a served module. It runs after
// all Provide phases, so languages that other plugins add in Provide are included.
type RegisterCodemirrorPhase struct{}

func (RegisterCodemirrorPhase) Begin(app *core.App) error {
	return codemirror.RegisterLanguages(app)
}

func (RegisterCodemirrorPhase) End(app *core.App) error {
	return nil
}
