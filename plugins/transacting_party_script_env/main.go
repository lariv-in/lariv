package main

import (
	"runtime"

	"github.com/google/uuid"
	"github.com/lariv-in/lariv/core"
)

func GetPlugin() core.Plugin {
	return core.Plugin{
		Name:            "lariv.transacting_party_script_env",
		Version:         "v0.0.1",
		CompilerVersion: runtime.Version(),
		Fingerprint:     uuid.MustParse("488ef3c6-f42c-4861-ade8-e15dbe2bc529"),
		Url:             "https://github.com/lariv-in/lariv/plugins/transacting_party_script_env",
		Dependencies: []core.PluginMeta{
			{
				Name:            "lariv.html_template",
				Version:         "v0.0.1",
				CompilerVersion: runtime.Version(),
				Fingerprint:     uuid.MustParse("69594f49-91ea-45f2-8a28-a11051d81810"),
				Url:             "https://github.com/lariv-in/lariv/plugins/html_template",
			},
			{
				Name:            "lariv.transacting_party",
				Version:         "v0.0.1",
				CompilerVersion: runtime.Version(),
				Fingerprint:     uuid.MustParse("7c277483-50aa-40cd-86ec-12a56c829a91"),
				Url:             "https://github.com/lariv-in/lariv/plugins/transacting_party",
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
		Register: []core.Phase{RegisterPhase{}},
	}
}
