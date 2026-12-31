package lib

import (
	_ "embed"

	"github.com/lariv-in/lariv/core"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

//go:embed js/lariv-notifications-init.js
var notificationsInitJS string

const notificationsInitTag = "lariv-notifications-init"

// RegisterComponents registers the notifications permission script during the Provide phase.
func RegisterComponents(app *core.App) error {
	return webcomponents.Register(app, webcomponents.Component{
		Tag:    notificationsInitTag,
		Source: notificationsInitJS,
	})
}
