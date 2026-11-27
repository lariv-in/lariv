package lib

import "github.com/lariv-in/lariv/core"

// Install wires the PWA plugin's config defaults, default service worker module,
// HTTP routes, head/topbar chrome, and bus services into app during Register.
func Install(app *core.App) error {
	if _, ok := app.GetItem[*PwaConfigSet]("config", busNamespace); !ok {
		app.SetItem(&PwaConfigSet{}, "config", busNamespace)
	}
	app.SetItem(&configHolder{app: app}, busNamespace, busConfigHolder)

	SeedExtensions(app)
	if err := RegisterServiceWorker(app, ServiceWorkerModule{
		Path:   defaultSWPath,
		Source: defaultSWJS,
		Order:  0,
	}); err != nil {
		return err
	}
	if err := mountRoutes(app); err != nil {
		return err
	}
	if err := installChrome(app); err != nil {
		return err
	}
	publishServices(app)
	return nil
}
