package lib

import (
	"runtime"

	"github.com/google/uuid"
	"github.com/lariv-in/lariv/core"
	financeproductslib "github.com/lariv-in/lariv/plugins/finance_products/lib"
	scriptenvlib "github.com/lariv-in/lariv/plugins/script_env/lib"
)

var (
	RegisterPhaseMeta = core.PhaseMeta{
		Name:        "lariv.finance_products_script_env.register",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("c020b9c7-ea4e-49db-9cf2-80e918e873e4"),
		Url:         "https://github.com/lariv-in/lariv/plugins/finance_products_script_env",
	}
)

func GetPlugin() core.Plugin {
	return core.Plugin{
		Name:            "lariv.finance_products_script_env",
		Version:         "v0.0.1",
		CompilerVersion: runtime.Version(),
		Fingerprint:     uuid.MustParse("8b1e373e-09b8-477f-900a-2a6eb599b7df"),
		Url:             "https://github.com/lariv-in/lariv/plugins/finance_products_script_env",
		Dependencies: []core.PluginMeta{
			{Name: "lariv.finance_products", Version: "v0.0.1", CompilerVersion: runtime.Version(), Fingerprint: uuid.MustParse("32987a82-435d-4899-8d88-5c2e41fe37a4"), Url: "https://github.com/lariv-in/lariv/plugins/finance_products"},
			{Name: "lariv.script_env", Version: "v0.0.1", CompilerVersion: runtime.Version(), Fingerprint: uuid.MustParse("78e58945-58c0-41e5-936b-2f3415654750"), Url: "https://github.com/lariv-in/lariv/plugins/script_env"},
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
