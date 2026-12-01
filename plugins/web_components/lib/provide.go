package lib

import (
	"github.com/lariv-in/lariv/core"
)

type ProvideWebComponentsPhase struct{}

func (ProvideWebComponentsPhase) Begin(app *core.App) error {
	app.SetItem(&map[string]Component{}, "web_components")
	SeedTopbarButtons(app)
	SeedHeadNodes(app)
	return RegisterEmbedded(app)
}

func (ProvideWebComponentsPhase) End(app *core.App) error {
	delete(*app, "web_components")
	return nil
}
