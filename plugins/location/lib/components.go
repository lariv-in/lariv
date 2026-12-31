package lib

import (
	_ "embed"

	"github.com/lariv-in/lariv/core"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

//go:embed js/lariv-location-init.js
var locationInitJS string

const locationInitTag = "lariv-location-init"

// RegisterComponents registers the geolocation permission script during the Provide phase.
func RegisterComponents(app *core.App) error {
	return webcomponents.Register(app, webcomponents.Component{
		Tag:    locationInitTag,
		Source: locationInitJS,
	})
}
