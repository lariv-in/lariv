// Package lib is the lariv.hr_overtime_script_env plugin. It exposes overtime
// entry reads, payout summaries, scan triggers, and HITL-gated overtime entry
// CRUD, approval decisions, and preferences updates.
package lib

import (
	"github.com/google/uuid"
	"github.com/lariv-in/lariv/core"
	hrovertimelib "github.com/lariv-in/lariv/plugins/hr_overtime/lib"
	scriptenvlib "github.com/lariv-in/lariv/plugins/script_env/lib"
)

var (
	// RegisterPhaseMeta identifies the Register phase for hr_overtime_script_env.
	RegisterPhaseMeta = core.PhaseMeta{
		Name:        "lariv.hr_overtime_script_env.register",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("3f9b01a8-ae89-4e14-a292-35de778126ec"),
		Url:         "https://github.com/lariv-in/lariv/plugins/hr_overtime_script_env",
	}
)

// RegisterPhase installs overtime script_env and HITL bindings.
type RegisterPhase struct{}

// Begin delegates to Install.
func (RegisterPhase) Begin(app *core.App) error { return Install(app) }

// End is a no-op.
func (RegisterPhase) End(app *core.App) error { return nil }

// GetPlugin returns the lariv.hr_overtime_script_env plugin definition.
func GetPlugin() core.Plugin {
	return core.Plugin{
		Name:        "lariv.hr_overtime_script_env",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("5022c64d-ae63-46aa-85ee-9c7fb497970c"),
		Url:         "https://github.com/lariv-in/lariv/plugins/hr_overtime_script_env",
		Dependencies: []core.PluginMeta{
			{Name: "lariv.html_template", Version: "v0.0.1", Fingerprint: uuid.MustParse("69594f49-91ea-45f2-8a28-a11051d81810"), Url: "https://github.com/lariv-in/lariv/plugins/html_template"},
			{Name: "lariv.hr_overtime", Version: "v0.0.1", Fingerprint: uuid.MustParse("568fc6b5-71b1-4d3c-9967-7bc8c47aa5b0"), Url: "https://github.com/lariv-in/lariv/plugins/hr_overtime"},
			{Name: "lariv.script_env", Version: "v0.0.1", Fingerprint: uuid.MustParse("78e58945-58c0-41e5-936b-2f3415654750"), Url: "https://github.com/lariv-in/lariv/plugins/script_env"},
		},
		Register: []core.Phase{
			{
				PhaseInterface: RegisterPhase{},
				PhaseMeta:      RegisterPhaseMeta,
				Dependencies: []core.PhaseMeta{
					hrovertimelib.RegisterPhaseMeta,
					scriptenvlib.RegisterPhaseMeta,
				},
			},
		},
	}
}
