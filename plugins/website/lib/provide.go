package lib

import (
	"github.com/lariv-in/lariv/core"
)

// ProvideWebsitePhase seeds the website extension maps on the bus and registers the
// plugin's web components. Other plugins can contribute template functions in their
// own Register phase.
type ProvideWebsitePhase struct{}

// Begin seeds website.template_funcs and registers embedded web components on app.
func (ProvideWebsitePhase) Begin(app *core.App) error {
	SeedExtensions(app)
	return RegisterComponents(app)
}

// End removes the website namespace from app during shutdown teardown.
func (ProvideWebsitePhase) End(app *core.App) error {
	delete(*app, "website")
	return nil
}
