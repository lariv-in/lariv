package lib

import (
	"runtime"

	"github.com/google/uuid"
	"github.com/lariv-in/lariv/core"
	financepurchaseslib "github.com/lariv-in/lariv/plugins/finance_purchases/lib"
	llmassistantlib "github.com/lariv-in/lariv/plugins/llm_assistant/lib"
	scriptenvlib "github.com/lariv-in/lariv/plugins/script_env/lib"
)

var (
	RegisterPhaseMeta = core.PhaseMeta{
		Name:        "lariv.finance_purchases_script_env.register",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("b53d5111-3886-479c-96fd-9305a6b6dd3d"),
		Url:         "https://github.com/lariv-in/lariv/plugins/finance_purchases_script_env",
	}
)

func GetPlugin() core.Plugin {
	return core.Plugin{
		Name:            "lariv.finance_purchases_script_env",
		Version:         "v0.0.1",
		CompilerVersion: runtime.Version(),
		Fingerprint:     uuid.MustParse("56d0bd84-86e8-4ede-8428-84c11ad6a21a"),
		Url:             "https://github.com/lariv-in/lariv/plugins/finance_purchases_script_env",
		Dependencies: []core.PluginMeta{
			{Name: "lariv.html_template", Version: "v0.0.1", CompilerVersion: runtime.Version(), Fingerprint: uuid.MustParse("69594f49-91ea-45f2-8a28-a11051d81810"), Url: "https://github.com/lariv-in/lariv/plugins/html_template"},
			{Name: "lariv.finance_purchases", Version: "v0.0.1", CompilerVersion: runtime.Version(), Fingerprint: uuid.MustParse("695a64db-1c3e-4a7d-8e02-ead58e788af0"), Url: "https://github.com/lariv-in/lariv/plugins/finance_purchases"},
			{Name: "lariv.script_env", Version: "v0.0.1", CompilerVersion: runtime.Version(), Fingerprint: uuid.MustParse("78e58945-58c0-41e5-936b-2f3415654750"), Url: "https://github.com/lariv-in/lariv/plugins/script_env"},
			{Name: "lariv.llm_assistant", Version: "v0.0.1", CompilerVersion: runtime.Version(), Fingerprint: uuid.MustParse("3240a284-125c-4873-8112-cbf265b98a59"), Url: "https://github.com/lariv-in/lariv/plugins/llm_assistant"},
		},
		Register: []core.Phase{
			{
				PhaseInterface: RegisterPhase{},
				PhaseMeta:      RegisterPhaseMeta,
				Dependencies: []core.PhaseMeta{
					financepurchaseslib.ProvidePhaseMeta,
					financepurchaseslib.RegisterPhaseMeta,
					scriptenvlib.RegisterPhaseMeta,
					llmassistantlib.ProvidePhaseMeta,
					llmassistantlib.RegisterPhaseMeta,
				},
			},
		},
	}
}
