package lib

import (
	"context"

	"github.com/lariv-in/lariv/core"
)

// The script_env plugin keeps a registry of named bindings that sandboxed Lua scripts
// can use, and runs those scripts. It consumes no bus keys.
//
// Published:
//
//	script_env.registry                      *Registry.
//	script_env.services.register_static      RegisterStaticFunc
//	script_env.services.register_contextual  RegisterContextualFunc
//	script_env.services.run                  RunFunc
//	script_env.services.binding_docs         func() []string
//	script_env.services.names                func() []string
//	script_env.services.stdlib_names         func() []string
//
// Consumers import this package only for the types (Ctx, Binding, NativeFn, Info, Kind)
// and reach behavior through the services above.
const (
	busNamespace = "script_env"
	busRegistry  = "registry"
)

// Unnamed function types published on the bus. They are aliases so GetItem[T]
// matches the stored value from any plugin.
type (
	RegisterStaticFunc     = func(name, doc string, value any) error
	RegisterContextualFunc = func(name, doc string, factory func(Ctx) Binding)
	RunFunc                = func(ctx context.Context, app *core.App, sessionID *int64, src string) (any, error)
)
