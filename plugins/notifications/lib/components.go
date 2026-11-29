package lib

import (
	_ "embed"

	"github.com/lariv-in/lariv/core"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

//go:embed js/lariv-notifications-button.js
var notificationsButtonJS string

const notificationsButtonTag = "lariv-notifications-button"

// RegisterComponents registers the permission button during the Provide phase.
func RegisterComponents(app *core.App) error {
	return webcomponents.Register(app, webcomponents.Component{
		Tag:    notificationsButtonTag,
		Source: notificationsButtonJS,
	})
}
