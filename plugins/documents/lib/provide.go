package lib

import "github.com/lariv-in/lariv/core"

// ProvidePhase initializes the documents extension hook maps on the app bus.
type ProvidePhase struct{}

// Begin seeds empty Lua, template, and detail-addon extension maps under the documents namespace.
func (ProvidePhase) Begin(app *core.App) error {
	seedLuaExtensions(app)
	seedTemplateExtensions(app)
	seedDetailExtensions(app)
	return nil
}

// End is a no-op; extension maps are not cleared on teardown.
func (ProvidePhase) End(app *core.App) error {
	return nil
}
