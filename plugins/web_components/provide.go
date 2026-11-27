package main

import (
	"github.com/lariv-in/lariv/core"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

type ProvideWebComponentsPhase struct{}

func (ProvideWebComponentsPhase) Begin(app *core.App) error {
	app.SetItem(&map[string]webcomponents.Component{}, "web_components")
	webcomponents.SeedTopbarButtons(app)
	webcomponents.SeedHeadNodes(app)
	return webcomponents.RegisterEmbedded(app)
}

func (ProvideWebComponentsPhase) End(app *core.App) error {
	delete(*app, "web_components")
	return nil
}
