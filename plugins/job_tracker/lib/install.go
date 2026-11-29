package lib

import (
	"errors"

	"github.com/lariv-in/lariv/core"
	dashboard "github.com/lariv-in/lariv/plugins/dashboard/lib"
	financeinvoices "github.com/lariv-in/lariv/plugins/finance_invoices/lib"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
)

// Install registers models, the schema migration, the invoice job_id hook, fragments, routes, and the dashboard tile.
func Install(app *core.App) error {
	if app == nil {
		return errors.New("app is nil")
	}
	if err := installModels(app); err != nil {
		return err
	}
	if err := installMigration(app); err != nil {
		return err
	}
	app.SetItem(financeinvoices.TransitionHook{
		ID:           "job_tracker",
		OnTransition: copyInvoiceJobIDTx,
	}, "finance_invoices", "transition_hooks", "job_tracker")
	if err := installFragments(app); err != nil {
		return err
	}
	if err := installRoutes(app); err != nil {
		return err
	}
	return installAppTile(app)
}

func installAppTile(app *core.App) error {
	key, err := httplib.Key(app, routeOwner, nameJobsList)
	if err != nil {
		return err
	}
	app.SetItem(dashboard.AppTile{
		Key:         "lariv.job_tracker",
		VerboseName: "Jobs",
		Route:       key,
		Icon:        "briefcase",
		Type:        dashboard.PluginTypeApp,
	}, "dashboard", "apps", "lariv.job_tracker")
	return nil
}
