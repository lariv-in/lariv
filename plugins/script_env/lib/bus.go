// Package lib implements the lariv.script_env plugin, which maintains a
// registry of named bindings exposed under the global `lariv` table and
// executes sandboxed Lua 5.1 scripts via gopher-lua. It consumes no bus keys.
//
// Bus keys published in Register:
//
//	script_env.registry                      *Registry
//	script_env.hitl                          *HITLHub
//	script_env.services.register_static      RegisterStaticFunc
//	script_env.services.register_contextual  RegisterContextualFunc
//	script_env.services.register_hitl        RegisterHITLFunc
//	script_env.services.resolve_hitl         ResolveHITLFunc
//	script_env.services.set_hitl_hooks       SetHITLHooksFunc
//	script_env.services.run                  RunFunc
//	script_env.services.binding_docs         func() []string
//	script_env.services.names                func() []string
//	script_env.services.stdlib_names         func() []string
//
// Consumers import this package only for its types (Ctx, Binding, NativeFn,
// Info, Kind, HITLBinding, HITLFormatterFunc, HITLDecision, HITLEvent,
// HITLRequest, HITLHooks) and reach runtime behavior through the bus services above.
package lib

import (
	"context"

	"github.com/a-h/templ"
	"github.com/lariv-in/lariv/core"
)

const (
	busNamespace = "script_env"
	busRegistry  = "registry"
	busHITL      = "hitl"
)

// Unnamed function types published on the bus. They are aliases so GetItem[T]
// matches the stored value from any plugin.
type (
	// RegisterStaticFunc registers a constant JSON-subset value visible to all scripts.
	RegisterStaticFunc = func(name, doc string, value any) error
	// RegisterContextualFunc registers a per-run factory returning a value or function Binding.
	RegisterContextualFunc = func(name, doc string, factory func(Ctx) Binding)
	// HITLFormatterFunc renders a pending HITL request's arguments into an HTML
	// component shown to the human reviewer before approving or denying.
	HITLFormatterFunc = func(ctx context.Context, app *core.App, args []any) (templ.Component, error)
	// RegisterHITLFunc registers or replaces a HITL-gated script binding.
	// Returns an error if Name, Run, or Format is missing.
	RegisterHITLFunc = func(b HITLBinding) error
	// ResolveHITLFunc delivers an approve/deny decision to a pending HITL request.
	ResolveHITLFunc = func(id string, approved bool) bool
	// SetHITLHooksFunc installs host callbacks for HITL user extraction, persistence, and event delivery.
	SetHITLHooksFunc = func(hooks HITLHooks)
	// RunFunc executes src in a fresh sandbox using DefaultLimits and returns its JSON-subset result.
	RunFunc = func(ctx context.Context, app *core.App, sessionID *int64, src string) (any, error)
)
