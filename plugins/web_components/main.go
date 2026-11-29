package main

import (
	"runtime"

	"github.com/google/uuid"
	"github.com/lariv-in/lariv/core"
)

func GetPlugin() core.Plugin {
	return core.Plugin{
		Name:            "lariv.web_components",
		Version:         "v0.0.1",
		CompilerVersion: runtime.Version(),
		Fingerprint:     uuid.MustParse("d9e07f18-cbd7-4018-88a7-45b66b7ff49c"),
		Url:             "https://github.com/lariv-in/lariv/plugins/web_components",
		Dependencies: []core.PluginMeta{
			{
				Name:            "lariv.html_template",
				Version:         "v0.0.1",
				CompilerVersion: runtime.Version(),
				Fingerprint:     uuid.MustParse("69594f49-91ea-45f2-8a28-a11051d81810"),
				Url:             "https://github.com/lariv-in/lariv/plugins/html_template",
			},
			{
				Name:            "lariv.http_server",
				Version:         "v0.0.1",
				CompilerVersion: runtime.Version(),
				Fingerprint:     uuid.MustParse("13d02b15-5b90-45f4-9530-8531cd408486"),
				Url:             "https://github.com/lariv-in/lariv/plugins/http_server",
			},
		},
		Provide:  []core.Phase{ProvideWebComponentsPhase{}},
		Register: []core.Phase{RegisterWebComponentsRoutePhase{}},
	}
}
