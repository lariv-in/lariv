// Package lib is the lariv.hr_holidays_script_env plugin. It exposes CRUD and
// schedule-resolution bindings for work schedules, holidays, and off blocks,
// with HITL-gated delete operations.
package lib

import (
	"github.com/google/uuid"
	"github.com/lariv-in/lariv/core"
	hrholidayslib "github.com/lariv-in/lariv/plugins/hr_holidays/lib"
	scriptenvlib "github.com/lariv-in/lariv/plugins/script_env/lib"
)

var (
	// RegisterPhaseMeta identifies the Register phase for hr_holidays_script_env.
	RegisterPhaseMeta = core.PhaseMeta{
		Name:        "lariv.hr_holidays_script_env.register",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("0a7bc7f0-0efc-4288-99e9-42ffbc61a1a5"),
		Url:         "https://github.com/lariv-in/lariv/plugins/hr_holidays_script_env",
	}
)

// RegisterPhase installs holiday/schedule script_env and HITL bindings.
type RegisterPhase struct{}

// Begin delegates to Install.
func (RegisterPhase) Begin(app *core.App) error { return Install(app) }

// End is a no-op.
func (RegisterPhase) End(app *core.App) error { return nil }

// GetPlugin returns the lariv.hr_holidays_script_env plugin definition.
func GetPlugin() core.Plugin {
	return core.Plugin{
		Name:        "lariv.hr_holidays_script_env",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("5d2f0814-304c-4a29-9015-fb619bb100a4"),
		Url:         "https://github.com/lariv-in/lariv/plugins/hr_holidays_script_env",
		Dependencies: []core.PluginMeta{
			{Name: "lariv.html_template", Version: "v0.0.1", Fingerprint: uuid.MustParse("69594f49-91ea-45f2-8a28-a11051d81810"), Url: "https://github.com/lariv-in/lariv/plugins/html_template"},
			{Name: "lariv.hr_holidays", Version: "v0.0.1", Fingerprint: uuid.MustParse("d1700691-b58f-4c52-b1ac-0246219b02d1"), Url: "https://github.com/lariv-in/lariv/plugins/hr_holidays"},
			{Name: "lariv.script_env", Version: "v0.0.1", Fingerprint: uuid.MustParse("78e58945-58c0-41e5-936b-2f3415654750"), Url: "https://github.com/lariv-in/lariv/plugins/script_env"},
		},
		Register: []core.Phase{
			{
				PhaseInterface: RegisterPhase{},
				PhaseMeta:      RegisterPhaseMeta,
				Dependencies: []core.PhaseMeta{
					hrholidayslib.RegisterPhaseMeta,
					scriptenvlib.RegisterPhaseMeta,
				},
			},
		},
	}
}
