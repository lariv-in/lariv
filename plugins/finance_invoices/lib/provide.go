package lib

import (
	"github.com/lariv-in/lariv/core"
)

// ProvidePhase seeds the finance_invoices extension maps on core.App during the Provide stage.
type ProvidePhase struct{}

// Begin initializes detail_menu_items, transition_hooks, pdf_extensions,
// hub_addons, and form_addons under the "finance_invoices" bus namespace.
func (ProvidePhase) Begin(app *core.App) error {
	SeedExtensions(app)
	return nil
}

// End removes the top-level "finance_invoices" bus namespace during teardown.
func (ProvidePhase) End(app *core.App) error {
	delete(*app, "finance_invoices")
	return nil
}
