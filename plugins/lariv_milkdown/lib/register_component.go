package lib

import (
	"github.com/lariv-in/lariv/core"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

// RegisterMilkdownComponentPhase registers the lariv-milkdown element. It runs after
// RegisterMilkdownRoutePhase, so the asset route is in the routes map when the asset URLs
// are resolved from it. web_components is a dependency, so its registry already exists.
type RegisterMilkdownComponentPhase struct{}

func (RegisterMilkdownComponentPhase) Begin(app *core.App) error {
	source, err := ComponentSource(app)
	if err != nil {
		return err
	}
	if err := webcomponents.Register(app, webcomponents.Component{
		Tag:    Tag,
		Source: source,
	}); err != nil {
		return err
	}
	crepeSource, err := CrepeComponentSource(app)
	if err != nil {
		return err
	}
	return webcomponents.Register(app, webcomponents.Component{
		Tag:    CrepeTag,
		Source: crepeSource,
	})
}

func (RegisterMilkdownComponentPhase) End(app *core.App) error {
	return nil
}
