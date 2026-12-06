package lib

import (
	"runtime"

	"github.com/google/uuid"
	"github.com/lariv-in/lariv/core"
	hrlib "github.com/lariv-in/lariv/plugins/hr/lib"
	llmassistantlib "github.com/lariv-in/lariv/plugins/llm_assistant/lib"
	scriptenvlib "github.com/lariv-in/lariv/plugins/script_env/lib"
)

var (
	RegisterPhaseMeta = core.PhaseMeta{
		Name:        "lariv.hr_script_env.register",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("69b87bfe-1a86-4bf0-a801-e25f820b4b61"),
		Url:         "https://github.com/lariv-in/lariv/plugins/hr_script_env",
	}
)

func GetPlugin() core.Plugin {
	return core.Plugin{
		Name:            "lariv.hr_script_env",
		Version:         "v0.0.1",
		CompilerVersion: runtime.Version(),
		Fingerprint:     uuid.MustParse("c4a91e5b-3b2e-4f8a-9c71-6d4e2a1b3f80"),
		Url:             "https://github.com/lariv-in/lariv/plugins/hr_script_env",
		Dependencies: []core.PluginMeta{
			{
				Name:            "lariv.html_template",
				Version:         "v0.0.1",
				CompilerVersion: runtime.Version(),
				Fingerprint:     uuid.MustParse("69594f49-91ea-45f2-8a28-a11051d81810"),
				Url:             "https://github.com/lariv-in/lariv/plugins/html_template",
			},
			{
				Name:            "lariv.hr",
				Version:         "v0.0.1",
				CompilerVersion: runtime.Version(),
				Fingerprint:     uuid.MustParse("d8021f80-2c78-4979-b5a1-716ab84d74f1"),
				Url:             "https://github.com/lariv-in/lariv/plugins/hr",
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
					hrlib.ProvidePhaseMeta,
					hrlib.RegisterPhaseMeta,
					scriptenvlib.RegisterPhaseMeta,
					llmassistantlib.ProvidePhaseMeta,
					llmassistantlib.RegisterPhaseMeta,
				},
			},
		},
	}
}
