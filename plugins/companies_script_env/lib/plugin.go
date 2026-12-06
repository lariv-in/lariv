package lib

import (
	"runtime"

	"github.com/google/uuid"
	"github.com/lariv-in/lariv/core"
	companieslib "github.com/lariv-in/lariv/plugins/companies/lib"
	llmassistantlib "github.com/lariv-in/lariv/plugins/llm_assistant/lib"
	scriptenvlib "github.com/lariv-in/lariv/plugins/script_env/lib"
)

var (
	RegisterPhaseMeta = core.PhaseMeta{
		Name:        "lariv.companies_script_env.register",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("184d3c06-566d-4069-92eb-866b4e3ab878"),
		Url:         "https://github.com/lariv-in/lariv/plugins/companies_script_env",
	}
)

func GetPlugin() core.Plugin {
	return core.Plugin{
		Name:            "lariv.companies_script_env",
		Version:         "v0.0.1",
		CompilerVersion: runtime.Version(),
		Fingerprint:     uuid.MustParse("ebaaf0b5-1a07-40a8-b0b6-1ca4bd516e33"),
		Url:             "https://github.com/lariv-in/lariv/plugins/companies_script_env",
		Dependencies: []core.PluginMeta{
			{
				Name:            "lariv.html_template",
				Version:         "v0.0.1",
				CompilerVersion: runtime.Version(),
				Fingerprint:     uuid.MustParse("69594f49-91ea-45f2-8a28-a11051d81810"),
				Url:             "https://github.com/lariv-in/lariv/plugins/html_template",
			},
			{
				Name:            "lariv.companies",
				Version:         "v0.0.1",
				CompilerVersion: runtime.Version(),
				Fingerprint:     uuid.MustParse("332f61c9-30eb-4840-919e-6ed77db50542"),
				Url:             "https://github.com/lariv-in/lariv/plugins/companies",
			},
			{
				Name:            "lariv.script_env",
				Version:         "v0.0.1",
				CompilerVersion: runtime.Version(),
				Fingerprint:     uuid.MustParse("78e58945-58c0-41e5-936b-2f3415654750"),
				Url:             "https://github.com/lariv-in/lariv/plugins/script_env",
			},
			{
				Name:            "lariv.llm_assistant",
				Version:         "v0.0.1",
				CompilerVersion: runtime.Version(),
				Fingerprint:     uuid.MustParse("3240a284-125c-4873-8112-cbf265b98a59"),
				Url:             "https://github.com/lariv-in/lariv/plugins/llm_assistant",
			},
		},
		Register: []core.Phase{
			{
				PhaseInterface: RegisterPhase{},
				PhaseMeta:      RegisterPhaseMeta,
				Dependencies: []core.PhaseMeta{
					companieslib.ProvideCompaniesPhaseMeta,
					companieslib.RegisterPhaseMeta,
					scriptenvlib.RegisterPhaseMeta,
					llmassistantlib.ProvidePhaseMeta,
					llmassistantlib.RegisterPhaseMeta,
				},
			},
		},
	}
}
