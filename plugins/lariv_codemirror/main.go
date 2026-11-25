package main

import (
	"runtime"

	"github.com/google/uuid"
	"github.com/lariv-in/lariv/core"
)

func GetPlugin() core.Plugin {
	return core.Plugin{
		Name:            "lariv.codemirror",
		Version:         "v0.0.1",
		CompilerVersion: runtime.Version(),
		Fingerprint:     uuid.MustParse("d6047760-0819-4294-b095-78bca2edfd61"),
		Url:             "https://github.com/lariv-in/lariv/plugins/lariv_codemirror",
		Dependencies: []core.PluginMeta{
			{
				Name:            "lariv.web_components",
				Version:         "v0.0.1",
				CompilerVersion: runtime.Version(),
				Fingerprint:     uuid.MustParse("d9e07f18-cbd7-4018-88a7-45b66b7ff49c"),
				Url:             "https://github.com/lariv-in/lariv/plugins/web_components",
			},
		},
		Provide:  []core.Phase{ProvideCodemirrorPhase{}},
		Register: []core.Phase{RegisterCodemirrorPhase{}},
	}
}
