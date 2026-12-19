// Package lib implements the lariv.transacting_party_script_env plugin, which
// registers transacting-party CRUD and search bindings in lariv.script_env and
// the HITL-gated delete_transacting_party binding in lariv.script_env.
//
// Bus keys read during Install (optional; skipped if absent or nil):
//
//	script_env.services.register_contextual  scriptenv.RegisterContextualFunc  (from lariv.script_env)
//	script_env.services.register_hitl        scriptenv.RegisterHITLFunc        (from lariv.script_env)
//
// Bus keys read when a binding is invoked:
//
//	transacting_party.services.create_transacting_party    party.CreateTransactingPartyFunc    (from lariv.transacting_party)
//	transacting_party.services.update_transacting_party    party.UpdateTransactingPartyFunc    (from lariv.transacting_party)
//	transacting_party.services.get_transacting_party       party.GetTransactingPartyFunc       (from lariv.transacting_party)
//	transacting_party.services.search_transacting_parties  party.SearchTransactingPartiesFunc  (from lariv.transacting_party)
//	transacting_party.services.delete_transacting_party    party.DeleteTransactingPartyFunc    (from lariv.transacting_party)
//
// It publishes no bus keys of its own.
package lib

import (
	"github.com/google/uuid"
	"github.com/lariv-in/lariv/core"
	scriptenvlib "github.com/lariv-in/lariv/plugins/script_env/lib"
	transactingpartylib "github.com/lariv-in/lariv/plugins/transacting_party/lib"
)

var (
	// RegisterPhaseMeta identifies the Register phase that installs transacting-party script and HITL bindings.
	RegisterPhaseMeta = core.PhaseMeta{
		Name:        "lariv.transacting_party_script_env.register",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("7a9e93d1-478c-4da8-a89c-43db514c0180"),
		Url:         "https://github.com/lariv-in/lariv/plugins/transacting_party_script_env",
	}
)

// GetPlugin returns the lariv.transacting_party_script_env plugin descriptor, dependencies, and Register phase.
func GetPlugin() core.Plugin {
	return core.Plugin{
		Name:        "lariv.transacting_party_script_env",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("488ef3c6-f42c-4861-ade8-e15dbe2bc529"),
		Url:         "https://github.com/lariv-in/lariv/plugins/transacting_party_script_env",
		Dependencies: []core.PluginMeta{
			{
				Name:        "lariv.html_template",
				Version:     "v0.0.1",
				Fingerprint: uuid.MustParse("69594f49-91ea-45f2-8a28-a11051d81810"),
				Url:         "https://github.com/lariv-in/lariv/plugins/html_template",
			},
			{
				Name:        "lariv.transacting_party",
				Version:     "v0.0.1",
				Fingerprint: uuid.MustParse("7c277483-50aa-40cd-86ec-12a56c829a91"),
				Url:         "https://github.com/lariv-in/lariv/plugins/transacting_party",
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
					transactingpartylib.RegisterPhaseMeta,
					scriptenvlib.RegisterPhaseMeta,
				},
			},
		},
	}
}
