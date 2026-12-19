package lib

import (
	"github.com/lariv-in/lariv/core"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

// RegisterGrapeJSRoutePhase mounts GET /grapejs/{file...} for the vendored GrapesJS CSS and JS.
type RegisterGrapeJSRoutePhase struct{}

// Begin mounts the embedded GrapesJS asset route on app.
func (RegisterGrapeJSRoutePhase) Begin(app *core.App) error {
	return RegisterRoutes(app)
}

// End is a no-op because the mounted route persists for the lifetime of the server.
func (RegisterGrapeJSRoutePhase) End(app *core.App) error {
	return nil
}

// RegisterGrapeJSComponentPhase registers the <lariv-grapejs> web component after the asset
// route is mounted so its cache-busted CSS and JS URLs can be embedded into the script source.
type RegisterGrapeJSComponentPhase struct{}

// Begin fills asset URLs into the lariv-grapejs bundle and registers it with lariv.web_components.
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

// End is a no-op because the registered component persists in lariv.web_components.
func (RegisterGrapeJSComponentPhase) End(app *core.App) error {
	return nil
}
