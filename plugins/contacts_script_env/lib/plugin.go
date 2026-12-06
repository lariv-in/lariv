package lib

import (
	"runtime"

	"github.com/google/uuid"
	"github.com/lariv-in/lariv/core"
	contactslib "github.com/lariv-in/lariv/plugins/contacts/lib"
	llmassistantlib "github.com/lariv-in/lariv/plugins/llm_assistant/lib"
	scriptenvlib "github.com/lariv-in/lariv/plugins/script_env/lib"
)

var (
	RegisterPhaseMeta = core.PhaseMeta{
		Name:        "lariv.contacts_script_env.register",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("38cfc340-7d17-48fc-8f97-330bfd872a5c"),
		Url:         "https://github.com/lariv-in/lariv/plugins/contacts_script_env",
	}
)

func GetPlugin() core.Plugin {
	return core.Plugin{
		Name:            "lariv.contacts_script_env",
		Version:         "v0.0.1",
		CompilerVersion: runtime.Version(),
		Fingerprint:     uuid.MustParse("c0cbb086-2583-4952-a19a-c2acc7a267be"),
		Url:             "https://github.com/lariv-in/lariv/plugins/contacts_script_env",
		Dependencies: []core.PluginMeta{
			{
				Name:            "lariv.html_template",
				Version:         "v0.0.1",
				CompilerVersion: runtime.Version(),
				Fingerprint:     uuid.MustParse("69594f49-91ea-45f2-8a28-a11051d81810"),
				Url:             "https://github.com/lariv-in/lariv/plugins/html_template",
			},
			{
				Name:            "lariv.contacts",
				Version:         "v0.0.1",
				CompilerVersion: runtime.Version(),
				Fingerprint:     uuid.MustParse("d5be0c53-600e-45c9-9299-646209a8d13e"),
				Url:             "https://github.com/lariv-in/lariv/plugins/contacts",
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
					contactslib.RegisterPhaseMeta,
					scriptenvlib.RegisterPhaseMeta,
					llmassistantlib.ProvidePhaseMeta,
					llmassistantlib.RegisterPhaseMeta,
				},
			},
		},
	}
}
