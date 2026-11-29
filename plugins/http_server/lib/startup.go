package lib

import "github.com/lariv-in/lariv/core"

// ServeStartupHook is invoked once when the HTTP server starts serving.
type ServeStartupHook func(*core.App) error

const serveStartupBusKey = "serve_startup"

// RegisterServeStartup appends a hook to run when `serve` starts.
func RegisterServeStartup(app *core.App, fn ServeStartupHook) {
	if app == nil || fn == nil {
		return
	}
	hooks, ok := app.GetItem[*[]ServeStartupHook]("http_server", serveStartupBusKey)
	if !ok || hooks == nil {
		slice := []ServeStartupHook{fn}
		app.SetItem(&slice, "http_server", serveStartupBusKey)
		return
	}
	*hooks = append(*hooks, fn)
}

// RunServeStartup executes all registered serve-startup hooks in registration order.
func RunServeStartup(app *core.App) error {
	hooks, ok := app.GetItem[*[]ServeStartupHook]("http_server", serveStartupBusKey)
	if !ok || hooks == nil {
		return nil
	}
	for _, fn := range *hooks {
		if err := fn(app); err != nil {
			return err
		}
	}
	return nil
}
