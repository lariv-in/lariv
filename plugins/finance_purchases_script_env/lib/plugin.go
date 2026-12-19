// Package lib implements the lariv.finance_purchases_script_env plugin, which
// registers the read-only search_purchases Lua binding in lariv.script_env and
// the HITL-gated delete_draft_purchase binding in lariv.script_env.
//
// Bus keys read during Install (optional; skipped if absent or nil):
//
//	script_env.services.register_contextual  scriptenv.RegisterContextualFunc  (from lariv.script_env)
//	script_env.services.register_hitl        scriptenv.RegisterHITLFunc        (from lariv.script_env)
//
// Bus keys read when a binding is invoked:
//
//	finance_purchases.services.search_purchases  financepurchases.SearchPurchasesFunc      (from lariv.finance_purchases)
//	finance_purchases.services.delete_draft      financepurchases.DeleteDraftPurchaseFunc  (from lariv.finance_purchases)
//
// It publishes no bus keys of its own.
package lib

import (
	"github.com/google/uuid"
	"github.com/lariv-in/lariv/core"
	financepurchaseslib "github.com/lariv-in/lariv/plugins/finance_purchases/lib"
	scriptenvlib "github.com/lariv-in/lariv/plugins/script_env/lib"
)

var (
	// RegisterPhaseMeta identifies the Register phase that installs finance purchase script and HITL bindings.
	RegisterPhaseMeta = core.PhaseMeta{
		Name:        "lariv.finance_purchases_script_env.register",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("b53d5111-3886-479c-96fd-9305a6b6dd3d"),
		Url:         "https://github.com/lariv-in/lariv/plugins/finance_purchases_script_env",
	}
)

// GetPlugin returns the lariv.finance_purchases_script_env plugin descriptor, dependencies, and Register phase.
func GetPlugin() core.Plugin {
	return core.Plugin{
		Name:        "lariv.finance_purchases_script_env",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("56d0bd84-86e8-4ede-8428-84c11ad6a21a"),
		Url:         "https://github.com/lariv-in/lariv/plugins/finance_purchases_script_env",
		Dependencies: []core.PluginMeta{
			{Name: "lariv.html_template", Version: "v0.0.1", Fingerprint: uuid.MustParse("69594f49-91ea-45f2-8a28-a11051d81810"), Url: "https://github.com/lariv-in/lariv/plugins/html_template"},
			{Name: "lariv.finance_purchases", Version: "v0.0.1", Fingerprint: uuid.MustParse("695a64db-1c3e-4a7d-8e02-ead58e788af0"), Url: "https://github.com/lariv-in/lariv/plugins/finance_purchases"},
			{Name: "lariv.script_env", Version: "v0.0.1", Fingerprint: uuid.MustParse("78e58945-58c0-41e5-936b-2f3415654750"), Url: "https://github.com/lariv-in/lariv/plugins/script_env"},
		},
		Register: []core.Phase{
			{
				PhaseInterface: RegisterPhase{},
				PhaseMeta:      RegisterPhaseMeta,
				Dependencies: []core.PhaseMeta{
					financepurchaseslib.ProvidePhaseMeta,
					financepurchaseslib.RegisterPhaseMeta,
					scriptenvlib.RegisterPhaseMeta,
				},
			},
		},
	}
}
