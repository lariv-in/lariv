package lib

import (
	"github.com/lariv-in/lariv/core"
)

// ProvideJsonDiffPhase registers the lariv-json-diff web component.
type ProvideJsonDiffPhase struct{}

// Begin registers all embedded JS bundles under lib/js into app's web_components registry.
func (ProvideJsonDiffPhase) Begin(app *core.App) error {
	return RegisterComponents(app)
}

// End is a no-op; the registered component lives until web_components tears down its registry.
func (ProvideJsonDiffPhase) End(app *core.App) error {
	return nil
}
