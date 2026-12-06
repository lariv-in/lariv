package lib

import (
	"runtime"

	"github.com/google/uuid"
	"github.com/lariv-in/lariv/core"
	financetaxeslib "github.com/lariv-in/lariv/plugins/finance_taxes/lib"
	scriptenvlib "github.com/lariv-in/lariv/plugins/script_env/lib"
)

var (
	RegisterPhaseMeta = core.PhaseMeta{
		Name:        "lariv.finance_taxes_script_env.register",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("2f6ad1d0-0e69-4ae9-a37a-870c33256cdb"),
		Url:         "https://github.com/lariv-in/lariv/plugins/finance_taxes_script_env",
	}
)

func GetPlugin() core.Plugin {
	return core.Plugin{
		Name:            "lariv.finance_taxes_script_env",
		Version:         "v0.0.1",
		CompilerVersion: runtime.Version(),
		Fingerprint:     uuid.MustParse("1c42c41e-d241-4c47-b694-cff1a201a281"),
		Url:             "https://github.com/lariv-in/lariv/plugins/finance_taxes_script_env",
		Dependencies: []core.PluginMeta{
			{Name: "lariv.finance_taxes", Version: "v0.0.1", CompilerVersion: runtime.Version(), Fingerprint: uuid.MustParse("9559bb24-fe18-4ee4-a0a2-2c912eb1f31a"), Url: "https://github.com/lariv-in/lariv/plugins/finance_taxes"},
			{Name: "lariv.script_env", Version: "v0.0.1", CompilerVersion: runtime.Version(), Fingerprint: uuid.MustParse("78e58945-58c0-41e5-936b-2f3415654750"), Url: "https://github.com/lariv-in/lariv/plugins/script_env"},
		},
		Register: []core.Phase{
			{
				PhaseInterface: RegisterPhase{},
				PhaseMeta:      RegisterPhaseMeta,
				Dependencies: []core.PhaseMeta{
					financetaxeslib.RegisterPhaseMeta,
					scriptenvlib.RegisterPhaseMeta,
				},
			},
		},
	}
}
