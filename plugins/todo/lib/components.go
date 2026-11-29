package lib

import (
	_ "embed"

	"github.com/lariv-in/lariv/core"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

//go:embed js/lariv-todo-checklist.js
var checklistJS string

const checklistTag = "lariv-todo-checklist"

// RegisterComponents registers the checklist custom element.
func RegisterComponents(app *core.App) error {
	return webcomponents.Register(app, webcomponents.Component{
		Tag:    checklistTag,
		Source: checklistJS,
	})
}
