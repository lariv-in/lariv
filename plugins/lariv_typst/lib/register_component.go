package lib

import (
	"github.com/lariv-in/lariv/core"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

// RegisterTypstComponentPhase registers the lariv-typst element. It runs after
// RegisterTypstRoutePhase, so the asset route is in the routes map when the asset URLs
// are resolved from it. web_components is a dependency, so its registry already exists.
type RegisterTypstComponentPhase struct{}

// Begin fills WASM and font asset URLs into the lariv-typst bundle and registers it with lariv.web_components.
func (RegisterTypstComponentPhase) Begin(app *core.App) error {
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
func (RegisterTypstComponentPhase) End(app *core.App) error {
	return nil
}
