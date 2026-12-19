package lib

import (
	"github.com/lariv-in/lariv/core"
)

// ProvidePhase registers the embedded lariv-todo-checklist web component.
type ProvidePhase struct{}

// Begin delegates to RegisterComponents to register the checklist custom element.
func (ProvidePhase) Begin(app *core.App) error {
	return RegisterComponents(app)
}

// End removes the "todo" namespace (including todo.hub) from the app bus during teardown.
func (ProvidePhase) End(app *core.App) error {
	delete(*app, "todo")
	return nil
}
