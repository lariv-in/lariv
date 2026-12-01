package lib

import (
	"github.com/lariv-in/lariv/core"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

// RegisterGrapeJSRoutePhase mounts GET /grapejs/{file...} for the vendored GrapesJS CSS.
type RegisterGrapeJSRoutePhase struct{}

func (RegisterGrapeJSRoutePhase) Begin(app *core.App) error {
	return RegisterRoutes(app)
}

func (RegisterGrapeJSRoutePhase) End(app *core.App) error {
	return nil
}

// RegisterGrapeJSComponentPhase registers the <lariv-grapejs> web component after the asset
// route is mounted so its cache-busted CSS URL can be embedded into the script source.
type RegisterGrapeJSComponentPhase struct{}

func (RegisterGrapeJSComponentPhase) Begin(app *core.App) error {
	source, err := ComponentSource(app)
	if err != nil {
		return err
	}
	return webcomponents.Register(app, webcomponents.Component{
		Tag:    Tag,
		Source: source,
	})
}

func (RegisterGrapeJSComponentPhase) End(app *core.App) error {
	return nil
}
