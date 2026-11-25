package main

import (
	"github.com/lariv-in/lariv/core"
	typstlib "github.com/lariv-in/lariv/plugins/lariv_typst/lib"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

// RegisterTypstComponentPhase registers the lariv-typst element. It runs after
// RegisterTypstRoutePhase, so the asset route is in the routes map when the asset URLs
// are resolved from it. web_components is a dependency, so its registry already exists.
type RegisterTypstComponentPhase struct{}

func (RegisterTypstComponentPhase) Begin(app *core.App) error {
	source, err := typstlib.ComponentSource(app)
	if err != nil {
		return err
	}
	return webcomponents.Register(app, webcomponents.Component{
		Tag:    typstlib.Tag,
		Source: source,
	})
}

func (RegisterTypstComponentPhase) End(app *core.App) error {
	return nil
}
