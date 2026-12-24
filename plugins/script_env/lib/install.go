package lib

import (
	"context"

	"github.com/lariv-in/lariv/core"
)

// Install creates the registry and publishes it and its services on the bus. Nothing
// is initialized lazily or in a Run phase: the plugin has no external resources.
func Install(app *core.App) error {
	reg := NewRegistry()
	hub := NewHITLHub()
	app.SetItem(reg, busNamespace, busRegistry)
	app.SetItem(hub, busNamespace, busHITL)
	app.SetItem(RegisterStaticFunc(reg.RegisterStatic), busNamespace, "services", "register_static")
	app.SetItem(RegisterContextualFunc(func(name, doc string, f func(Ctx) Binding) {
		reg.RegisterContextual(name, doc, f)
	}), busNamespace, "services", "register_contextual")
	app.SetItem(RegisterHITLFunc(func(b HITLBinding) error {
		return hub.Register(reg, b)
	}), busNamespace, "services", "register_hitl")
	app.SetItem(ResolveHITLFunc(hub.ResolveApproval), busNamespace, "services", "resolve_hitl")
	app.SetItem(SetHITLHooksFunc(hub.SetHooks), busNamespace, "services", "set_hitl_hooks")
	app.SetItem(RunFunc(func(ctx context.Context, a *core.App, sessionID *int64, src string) (any, error) {
		return Run(Ctx{Context: ctx, App: a, SessionID: sessionID}, reg, src, DefaultLimits)
	}), busNamespace, "services", "run")
	app.SetItem(func() []string { return reg.BindingDocs() }, busNamespace, "services", "binding_docs")
	app.SetItem(func() []string { return reg.AllNames() }, busNamespace, "services", "names")
	app.SetItem(func() []string { return StdlibNames() }, busNamespace, "services", "stdlib_names")
	return nil
}
