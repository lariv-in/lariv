// Package lib is the lariv.hr_id_cards_script_env plugin. It exposes
// template-only ID card preference reads and HITL-gated template updates.
// Signing keys and signature VNodes are strictly excluded.
package lib

import (
	"github.com/google/uuid"
	"github.com/lariv-in/lariv/core"
	hridcardslib "github.com/lariv-in/lariv/plugins/hr_id_cards/lib"
	scriptenvlib "github.com/lariv-in/lariv/plugins/script_env/lib"
)

var (
	// RegisterPhaseMeta identifies the Register phase for hr_id_cards_script_env.
	RegisterPhaseMeta = core.PhaseMeta{
		Name:        "lariv.hr_id_cards_script_env.register",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("c9d8cbc1-1b42-48cb-bb22-7851779be088"),
		Url:         "https://github.com/lariv-in/lariv/plugins/hr_id_cards_script_env",
	}
)

// RegisterPhase installs ID card template script_env and HITL bindings.
type RegisterPhase struct{}

// Begin delegates to Install.
func (RegisterPhase) Begin(app *core.App) error { return Install(app) }

// End is a no-op.
func (RegisterPhase) End(app *core.App) error { return nil }

// GetPlugin returns the lariv.hr_id_cards_script_env plugin definition.
func GetPlugin() core.Plugin {
	return core.Plugin{
		Name:        "lariv.hr_id_cards_script_env",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("3862907b-f654-49b0-8800-a312ef8d3c89"),
		Url:         "https://github.com/lariv-in/lariv/plugins/hr_id_cards_script_env",
		Dependencies: []core.PluginMeta{
			{Name: "lariv.html_template", Version: "v0.0.1", Fingerprint: uuid.MustParse("69594f49-91ea-45f2-8a28-a11051d81810"), Url: "https://github.com/lariv-in/lariv/plugins/html_template"},
			{Name: "lariv.hr_id_cards", Version: "v0.0.1", Fingerprint: uuid.MustParse("4c9b2e8e-6f4a-4e2c-9a1e-8c7b6d5e4f3a"), Url: "https://github.com/lariv-in/lariv/plugins/hr_id_cards"},
			{Name: "lariv.script_env", Version: "v0.0.1", Fingerprint: uuid.MustParse("78e58945-58c0-41e5-936b-2f3415654750"), Url: "https://github.com/lariv-in/lariv/plugins/script_env"},
		},
		Register: []core.Phase{
			{
				PhaseInterface: RegisterPhase{},
				PhaseMeta:      RegisterPhaseMeta,
				Dependencies: []core.PhaseMeta{
					hridcardslib.ProvidePhaseMeta,
					hridcardslib.RegisterPhaseMeta,
					scriptenvlib.RegisterPhaseMeta,
				},
			},
		},
	}
}
