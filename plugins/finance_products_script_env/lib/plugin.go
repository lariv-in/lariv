// Package lib implements the lariv.finance_products_script_env plugin, which
// registers the read-only get_product Lua binding in lariv.script_env.
//
// Bus keys read during Install (optional; skipped if absent or nil):
//
//	script_env.services.register_contextual  scriptenv.RegisterContextualFunc  (from lariv.script_env)
//
// Bus keys read when get_product is invoked:
//
//	finance_products.services.get_product  financeproducts.GetProductFunc  (from lariv.finance_products)
//
// It publishes no bus keys of its own and registers no HITL bindings.
package lib

import (
	"github.com/google/uuid"
	"github.com/lariv-in/lariv/core"
	financeproductslib "github.com/lariv-in/lariv/plugins/finance_products/lib"
	scriptenvlib "github.com/lariv-in/lariv/plugins/script_env/lib"
)

var (
	// RegisterPhaseMeta identifies the Register phase that installs the get_product script binding.
	RegisterPhaseMeta = core.PhaseMeta{
		Name:        "lariv.finance_products_script_env.register",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("c020b9c7-ea4e-49db-9cf2-80e918e873e4"),
		Url:         "https://github.com/lariv-in/lariv/plugins/finance_products_script_env",
	}
)

// GetPlugin returns the lariv.finance_products_script_env plugin descriptor, dependencies, and Register phase.
func GetPlugin() core.Plugin {
	return core.Plugin{
		Name:        "lariv.finance_products_script_env",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("8b1e373e-09b8-477f-900a-2a6eb599b7df"),
		Url:         "https://github.com/lariv-in/lariv/plugins/finance_products_script_env",
		Dependencies: []core.PluginMeta{
			{Name: "lariv.finance_products", Version: "v0.0.1", Fingerprint: uuid.MustParse("32987a82-435d-4899-8d88-5c2e41fe37a4"), Url: "https://github.com/lariv-in/lariv/plugins/finance_products"},
			{Name: "lariv.script_env", Version: "v0.0.1", Fingerprint: uuid.MustParse("78e58945-58c0-41e5-936b-2f3415654750"), Url: "https://github.com/lariv-in/lariv/plugins/script_env"},
		},
		Register: []core.Phase{
			{
				PhaseInterface: RegisterPhase{},
				PhaseMeta:      RegisterPhaseMeta,
				Dependencies: []core.PhaseMeta{
					financeproductslib.RegisterPhaseMeta,
					scriptenvlib.RegisterPhaseMeta,
				},
			},
		},
	}
}
