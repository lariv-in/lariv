package lib

import (
	_ "embed"

	"github.com/lariv-in/lariv/core"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

//go:embed js/lariv-input-movement-lines.js
var movementLinesJS string

const movementLinesTag = "lariv-input-movement-lines"

// RegisterComponents registers the embedded lariv-input-movement-lines custom
// element with lariv.web_components.
func RegisterComponents(app *core.App) error {
	return webcomponents.Register(app, webcomponents.Component{
		Tag:    movementLinesTag,
		Source: movementLinesJS,
	})
}
