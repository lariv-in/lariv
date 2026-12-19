package lib

import (
	"github.com/lariv-in/lariv/core"
)

// ProvidePgDBPhase initializes the pgdb namespace on the App bus so other
// plugins can register PrepareConn hooks before the database pool is opened.
type ProvidePgDBPhase struct{}

// Begin creates an empty hook map at (BusNamespace, PrepareConnKey).
func (ProvidePgDBPhase) Begin(app *core.App) error {
	app.SetItem(&map[string]any{}, BusNamespace, PrepareConnKey)
	return nil
}

// End removes the entire BusNamespace entry from app during LIFO teardown.
func (ProvidePgDBPhase) End(app *core.App) error {
	delete(*app, BusNamespace)
	return nil
}
