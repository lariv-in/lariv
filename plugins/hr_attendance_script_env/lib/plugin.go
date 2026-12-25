// Package lib is the lariv.hr_attendance_script_env plugin. It exposes
// attendance reads, punch_in/punch_out, and HITL-gated manual attendance CRUD.
package lib

import (
	"github.com/google/uuid"
	"github.com/lariv-in/lariv/core"
	hrlib "github.com/lariv-in/lariv/plugins/hr/lib"
	hrattendancelib "github.com/lariv-in/lariv/plugins/hr_attendance/lib"
	scriptenvlib "github.com/lariv-in/lariv/plugins/script_env/lib"
)

var (
	// RegisterPhaseMeta identifies the Register phase for hr_attendance_script_env.
	RegisterPhaseMeta = core.PhaseMeta{
		Name:        "lariv.hr_attendance_script_env.register",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("94a3ada0-a94d-41e9-805b-1b6557641622"),
		Url:         "https://github.com/lariv-in/lariv/plugins/hr_attendance_script_env",
	}
)

// RegisterPhase installs attendance script_env and HITL bindings.
type RegisterPhase struct{}

// Begin delegates to Install.
func (RegisterPhase) Begin(app *core.App) error { return Install(app) }

// End is a no-op.
func (RegisterPhase) End(app *core.App) error { return nil }

// GetPlugin returns the lariv.hr_attendance_script_env plugin definition.
func GetPlugin() core.Plugin {
	return core.Plugin{
		Name:        "lariv.hr_attendance_script_env",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("591fa9b7-2c57-428e-8ea9-4a0d1ed91fe9"),
		Url:         "https://github.com/lariv-in/lariv/plugins/hr_attendance_script_env",
		Dependencies: []core.PluginMeta{
			{Name: "lariv.html_template", Version: "v0.0.1", Fingerprint: uuid.MustParse("69594f49-91ea-45f2-8a28-a11051d81810"), Url: "https://github.com/lariv-in/lariv/plugins/html_template"},
			{Name: "lariv.hr", Version: "v0.0.1", Fingerprint: uuid.MustParse("d8021f80-2c78-4979-b5a1-716ab84d74f1"), Url: "https://github.com/lariv-in/lariv/plugins/hr"},
			{Name: "lariv.hr_attendance", Version: "v0.0.1", Fingerprint: uuid.MustParse("78a8bf88-c55b-433d-9be0-a1357b04fe29"), Url: "https://github.com/lariv-in/lariv/plugins/hr_attendance"},
			{Name: "lariv.script_env", Version: "v0.0.1", Fingerprint: uuid.MustParse("78e58945-58c0-41e5-936b-2f3415654750"), Url: "https://github.com/lariv-in/lariv/plugins/script_env"},
		},
		Register: []core.Phase{
			{
				PhaseInterface: RegisterPhase{},
				PhaseMeta:      RegisterPhaseMeta,
				Dependencies: []core.PhaseMeta{
					hrlib.ProvidePhaseMeta,
					hrlib.RegisterPhaseMeta,
					hrattendancelib.RegisterPhaseMeta,
					scriptenvlib.RegisterPhaseMeta,
				},
			},
		},
	}
}
