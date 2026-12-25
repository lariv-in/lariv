// Package lib is the lariv.hr_leaves_script_env plugin. It exposes leave
// applications, journal, balances, and allocation reads/writes in script_env
// and registers HITL-gated delete, decision, journal, and allocation mutations.
package lib

import (
	"github.com/google/uuid"
	"github.com/lariv-in/lariv/core"
	hrleaveslib "github.com/lariv-in/lariv/plugins/hr_leaves/lib"
	scriptenvlib "github.com/lariv-in/lariv/plugins/script_env/lib"
)

var (
	// RegisterPhaseMeta identifies the Register phase for hr_leaves_script_env.
	RegisterPhaseMeta = core.PhaseMeta{
		Name:        "lariv.hr_leaves_script_env.register",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("8b8b68de-81c3-4af2-ac59-a45a6c1d3c8e"),
		Url:         "https://github.com/lariv-in/lariv/plugins/hr_leaves_script_env",
	}
)

// RegisterPhase installs leave script_env and HITL bindings.
type RegisterPhase struct{}

// Begin delegates to Install.
func (RegisterPhase) Begin(app *core.App) error { return Install(app) }

// End is a no-op.
func (RegisterPhase) End(app *core.App) error { return nil }

// GetPlugin returns the lariv.hr_leaves_script_env plugin definition.
func GetPlugin() core.Plugin {
	return core.Plugin{
		Name:        "lariv.hr_leaves_script_env",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("21e619a5-b5f7-45dc-8535-1191c2004fbd"),
		Url:         "https://github.com/lariv-in/lariv/plugins/hr_leaves_script_env",
		Dependencies: []core.PluginMeta{
			{Name: "lariv.html_template", Version: "v0.0.1", Fingerprint: uuid.MustParse("69594f49-91ea-45f2-8a28-a11051d81810"), Url: "https://github.com/lariv-in/lariv/plugins/html_template"},
			{Name: "lariv.hr_leaves", Version: "v0.0.1", Fingerprint: uuid.MustParse("550b5ca1-4378-428d-be64-9d3ea47fa47b"), Url: "https://github.com/lariv-in/lariv/plugins/hr_leaves"},
			{Name: "lariv.script_env", Version: "v0.0.1", Fingerprint: uuid.MustParse("78e58945-58c0-41e5-936b-2f3415654750"), Url: "https://github.com/lariv-in/lariv/plugins/script_env"},
		},
		Register: []core.Phase{
			{
				PhaseInterface: RegisterPhase{},
				PhaseMeta:      RegisterPhaseMeta,
				Dependencies: []core.PhaseMeta{
					hrleaveslib.RegisterPhaseMeta,
					scriptenvlib.RegisterPhaseMeta,
				},
			},
		},
	}
}
