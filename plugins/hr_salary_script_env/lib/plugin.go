// Package lib is the lariv.hr_salary_script_env plugin. It exposes employee
// salary structure reads, searches, formula evaluation, preferences reads, and
// HITL-gated salary CRUD and default preferences updates.
package lib

import (
	"github.com/google/uuid"
	"github.com/lariv-in/lariv/core"
	hrsalarylib "github.com/lariv-in/lariv/plugins/hr_salary/lib"
	scriptenvlib "github.com/lariv-in/lariv/plugins/script_env/lib"
)

var (
	// RegisterPhaseMeta identifies the Register phase for hr_salary_script_env.
	RegisterPhaseMeta = core.PhaseMeta{
		Name:        "lariv.hr_salary_script_env.register",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("16f73a8a-9386-4a16-be2f-7f6093013c72"),
		Url:         "https://github.com/lariv-in/lariv/plugins/hr_salary_script_env",
	}
)

// RegisterPhase installs salary script_env and HITL bindings.
type RegisterPhase struct{}

// Begin delegates to Install.
func (RegisterPhase) Begin(app *core.App) error { return Install(app) }

// End is a no-op.
func (RegisterPhase) End(app *core.App) error { return nil }

// GetPlugin returns the lariv.hr_salary_script_env plugin definition.
func GetPlugin() core.Plugin {
	return core.Plugin{
		Name:        "lariv.hr_salary_script_env",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("2914230a-0c8b-4d39-b7d0-e6bc57ce4d8e"),
		Url:         "https://github.com/lariv-in/lariv/plugins/hr_salary_script_env",
		Dependencies: []core.PluginMeta{
			{Name: "lariv.html_template", Version: "v0.0.1", Fingerprint: uuid.MustParse("69594f49-91ea-45f2-8a28-a11051d81810"), Url: "https://github.com/lariv-in/lariv/plugins/html_template"},
			{Name: "lariv.hr_salary", Version: "v0.0.1", Fingerprint: uuid.MustParse("642b9a9f-e08d-4adc-8e47-ce8b569265b2"), Url: "https://github.com/lariv-in/lariv/plugins/hr_salary"},
			{Name: "lariv.script_env", Version: "v0.0.1", Fingerprint: uuid.MustParse("78e58945-58c0-41e5-936b-2f3415654750"), Url: "https://github.com/lariv-in/lariv/plugins/script_env"},
		},
		Register: []core.Phase{
			{
				PhaseInterface: RegisterPhase{},
				PhaseMeta:      RegisterPhaseMeta,
				Dependencies: []core.PhaseMeta{
					hrsalarylib.RegisterPhaseMeta,
					scriptenvlib.RegisterPhaseMeta,
				},
			},
		},
	}
}
