package lib

import (
	_ "embed"

	"github.com/lariv-in/lariv/core"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

//go:embed js/lariv-pwa-init.js
var larivPwaInitJS string

const pwaInitTag = "lariv-pwa-init"

// RegisterComponents registers the PWA install prompt script during the Provide phase.
func RegisterComponents(app *core.App) error {
	return webcomponents.Register(app, webcomponents.Component{
		Tag:    pwaInitTag,
		Source: larivPwaInitJS,
	})
}
