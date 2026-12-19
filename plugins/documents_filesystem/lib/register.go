package lib

import "github.com/lariv-in/lariv/core"

// RegisterPhase patches the documents Lua environment, text/HTML templates,
// and Lua tooltip with read-only filesystem access.
type RegisterPhase struct{}

// Begin calls Install to register all four patches on lariv.documents.
func (RegisterPhase) Begin(app *core.App) error {
	return Install(app)
}

// End is a no-op; the registered patches remain attached to lariv.documents.
func (RegisterPhase) End(app *core.App) error {
	return nil
}
