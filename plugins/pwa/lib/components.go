package lib

import (
	_ "embed"

	"github.com/lariv-in/lariv/core"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

//go:embed js/lariv-pwa-install.js
var larivPwaInstallJS string

// RegisterComponents registers the PWA custom elements during the Provide phase.
func RegisterComponents(app *core.App) error {
	return webcomponents.Register(app, webcomponents.Component{
		Tag:    "lariv-pwa-install",
		Source: larivPwaInstallJS,
	})
}
