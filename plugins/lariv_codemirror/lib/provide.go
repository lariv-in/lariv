package lib

import (
	"github.com/lariv-in/lariv/core"
)

// ProvideCodemirrorPhase seeds the language provider and registers the editor elements.
// web_components runs its Provide first, because this plugin depends on it, so the component
// registry already exists on the app bus. Other plugins add languages to the provider in their
// own Provide phase; RegisterCodemirrorPhase reads them.
type ProvideCodemirrorPhase struct{}

func (ProvideCodemirrorPhase) Begin(app *core.App) error {
	app.SetItem(&map[string]any{}, BusNamespace, LanguagesKey)
	if err := RegisterComponents(app); err != nil {
		return err
	}
	return SeedDefaultLanguages(app)
}

func (ProvideCodemirrorPhase) End(app *core.App) error {
	delete(*app, BusNamespace)
	return nil
}
