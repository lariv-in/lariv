package lib

import (
	"github.com/lariv-in/lariv/core"
)

// ProvideWebComponentsPhase initializes the web_components registry, seeds the
// topbar button and head node collections, and registers embedded JS modules.
type ProvideWebComponentsPhase struct{}

// Begin seeds ("web_components"), topbar_buttons, and head_nodes on app and
// calls RegisterEmbedded.
func (ProvideWebComponentsPhase) Begin(app *core.App) error {
	app.SetItem(&map[string]Component{}, "web_components")
	SeedTopbarButtons(app)
	SeedHeadNodes(app)
	return RegisterEmbedded(app)
}

// End removes the "web_components" registry from app. The head_nodes and
// topbar_buttons collections live at top-level keys and are intentionally left intact.
func (ProvideWebComponentsPhase) End(app *core.App) error {
	delete(*app, "web_components")
	return nil
}
