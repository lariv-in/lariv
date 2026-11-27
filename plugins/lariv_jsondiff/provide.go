package main

import (
	"github.com/lariv-in/lariv/core"
	jsondifflib "github.com/lariv-in/lariv/plugins/lariv_jsondiff/lib"
)

// ProvideJsonDiffPhase registers the lariv-json-diff web component.
type ProvideJsonDiffPhase struct{}

func (ProvideJsonDiffPhase) Begin(app *core.App) error {
	return jsondifflib.RegisterComponents(app)
}

func (ProvideJsonDiffPhase) End(app *core.App) error {
	return nil
}
