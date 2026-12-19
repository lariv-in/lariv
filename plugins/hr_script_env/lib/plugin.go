// Package lib is the lariv.hr_script_env plugin. It exposes HR read, leave,
// and attendance operations as contextual Lua script_env bindings and registers
// HITL-gated destructive employee actions in script_env.
//
// Bus keys consumed by this plugin (looked up lazily at call time unless noted):
//
//	script_env.services.register_contextual   scriptenv.RegisterContextualFunc (Register)
//	script_env.services.register_hitl         scriptenv.RegisterHITLFunc (Register)
//	hr.services.*                             employee, ex-employee, applicant, preferences, leave, and attendance services
//	hr_leaves.services.leave_balances         optional preferred source for leave_journal_balances
//	users.current_user                        optional fallback for user_id / approver_id / manager_id
package lib

import (
	"github.com/google/uuid"
	"github.com/lariv-in/lariv/core"
	hrlib "github.com/lariv-in/lariv/plugins/hr/lib"
	scriptenvlib "github.com/lariv-in/lariv/plugins/script_env/lib"
)

var (
	// RegisterPhaseMeta identifies the Register phase that installs HR
	// script_env bindings and script_env HITL actions.
	RegisterPhaseMeta = core.PhaseMeta{
		Name:        "lariv.hr_script_env.register",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("69b87bfe-1a86-4bf0-a801-e25f820b4b61"),
		Url:         "https://github.com/lariv-in/lariv/plugins/hr_script_env",
	}
)

// GetPlugin returns the lariv.hr_script_env plugin definition.
// It depends on html_template, hr, and script_env.
func GetPlugin() core.Plugin {
	return core.Plugin{
		Name:        "lariv.hr_script_env",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("c4a91e5b-3b2e-4f8a-9c71-6d4e2a1b3f80"),
		Url:         "https://github.com/lariv-in/lariv/plugins/hr_script_env",
		Dependencies: []core.PluginMeta{
			{
				Name:        "lariv.html_template",
				Version:     "v0.0.1",
				Fingerprint: uuid.MustParse("69594f49-91ea-45f2-8a28-a11051d81810"),
				Url:         "https://github.com/lariv-in/lariv/plugins/html_template",
			},
			{
				Name:        "lariv.hr",
				Version:     "v0.0.1",
				Fingerprint: uuid.MustParse("d8021f80-2c78-4979-b5a1-716ab84d74f1"),
				Url:         "https://github.com/lariv-in/lariv/plugins/hr",
			},
			{
				Name:        "lariv.script_env",
				Version:     "v0.0.1",
				Fingerprint: uuid.MustParse("78e58945-58c0-41e5-936b-2f3415654750"),
				Url:         "https://github.com/lariv-in/lariv/plugins/script_env",
			},
		},
		Register: []core.Phase{
			{
				PhaseInterface: RegisterPhase{},
				PhaseMeta:      RegisterPhaseMeta,
				Dependencies: []core.PhaseMeta{
					hrlib.ProvidePhaseMeta,
					hrlib.RegisterPhaseMeta,
					scriptenvlib.RegisterPhaseMeta,
				},
			},
		},
	}
}
