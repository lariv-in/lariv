package lib

import (
	"runtime"

	"github.com/google/uuid"
	"github.com/lariv-in/lariv/core"
	financeinvoiceslib "github.com/lariv-in/lariv/plugins/finance_invoices/lib"
	llmassistantlib "github.com/lariv-in/lariv/plugins/llm_assistant/lib"
	scriptenvlib "github.com/lariv-in/lariv/plugins/script_env/lib"
)

var (
	RegisterPhaseMeta = core.PhaseMeta{
		Name:        "lariv.finance_invoices_script_env.register",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("4b5a5e4a-5a71-4003-b604-1bb8e3ca6825"),
		Url:         "https://github.com/lariv-in/lariv/plugins/finance_invoices_script_env",
	}
)

func GetPlugin() core.Plugin {
	return core.Plugin{
		Name:            "lariv.finance_invoices_script_env",
		Version:         "v0.0.1",
		CompilerVersion: runtime.Version(),
		Fingerprint:     uuid.MustParse("cfc7c9a7-d3e6-4edc-8754-6e8939e39451"),
		Url:             "https://github.com/lariv-in/lariv/plugins/finance_invoices_script_env",
		Dependencies: []core.PluginMeta{
			{Name: "lariv.html_template", Version: "v0.0.1", CompilerVersion: runtime.Version(), Fingerprint: uuid.MustParse("69594f49-91ea-45f2-8a28-a11051d81810"), Url: "https://github.com/lariv-in/lariv/plugins/html_template"},
			{Name: "lariv.finance_invoices", Version: "v0.0.1", CompilerVersion: runtime.Version(), Fingerprint: uuid.MustParse("0c5955d2-1cdc-471b-a94a-8f8c704d72c6"), Url: "https://github.com/lariv-in/lariv/plugins/finance_invoices"},
			{Name: "lariv.script_env", Version: "v0.0.1", CompilerVersion: runtime.Version(), Fingerprint: uuid.MustParse("78e58945-58c0-41e5-936b-2f3415654750"), Url: "https://github.com/lariv-in/lariv/plugins/script_env"},
			{Name: "lariv.llm_assistant", Version: "v0.0.1", CompilerVersion: runtime.Version(), Fingerprint: uuid.MustParse("3240a284-125c-4873-8112-cbf265b98a59"), Url: "https://github.com/lariv-in/lariv/plugins/llm_assistant"},
		},
		Register: []core.Phase{
			{
				PhaseInterface: RegisterPhase{},
				PhaseMeta:      RegisterPhaseMeta,
				Dependencies: []core.PhaseMeta{
					financeinvoiceslib.ProvidePhaseMeta,
					financeinvoiceslib.RegisterPhaseMeta,
					scriptenvlib.RegisterPhaseMeta,
					llmassistantlib.ProvidePhaseMeta,
					llmassistantlib.RegisterPhaseMeta,
				},
			},
		},
	}
}
