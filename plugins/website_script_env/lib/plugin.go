package lib

import (
	"runtime"

	"github.com/google/uuid"
	"github.com/lariv-in/lariv/core"
	llmassistantlib "github.com/lariv-in/lariv/plugins/llm_assistant/lib"
	scriptenvlib "github.com/lariv-in/lariv/plugins/script_env/lib"
	websitelib "github.com/lariv-in/lariv/plugins/website/lib"
)

var (
	RegisterPhaseMeta = core.PhaseMeta{
		Name:        "lariv.website_script_env.register",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("ba185194-df2e-43c6-8877-7a0fa5bf2d0b"),
		Url:         "https://github.com/lariv-in/lariv/plugins/website_script_env",
	}
)

func GetPlugin() core.Plugin {
	return core.Plugin{
		Name:            "lariv.website_script_env",
		Version:         "v0.0.1",
		CompilerVersion: runtime.Version(),
		Fingerprint:     uuid.MustParse("b1e41a9c-bf39-4ebf-8f3f-29187ef87e45"),
		Url:             "https://github.com/lariv-in/lariv/plugins/website_script_env",
		Dependencies: []core.PluginMeta{
			{
				Name:            "lariv.html_template",
				Version:         "v0.0.1",
				CompilerVersion: runtime.Version(),
				Fingerprint:     uuid.MustParse("69594f49-91ea-45f2-8a28-a11051d81810"),
				Url:             "https://github.com/lariv-in/lariv/plugins/html_template",
			},
			{
				Name:            "lariv.website",
				Version:         "v0.0.1",
				CompilerVersion: runtime.Version(),
				Fingerprint:     uuid.MustParse("e4cf284a-e717-4ae0-8f84-6eff367b317d"),
				Url:             "https://github.com/lariv-in/lariv/plugins/website",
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
					websitelib.ProvideWebsitePhaseMeta,
					websitelib.RegisterPhaseMeta,
					scriptenvlib.RegisterPhaseMeta,
					llmassistantlib.ProvidePhaseMeta,
					llmassistantlib.RegisterPhaseMeta,
				},
			},
		},
	}
}
