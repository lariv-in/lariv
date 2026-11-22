package main

import (
	"runtime"

	"github.com/lariv-in/lariv/core"
)

func GetPlugin() core.Plugin {
	return core.Plugin{
		Name:            "lariv.web_components",
		Version:         "v0.0.1",
		CompilerVersion: runtime.Version(),
		Url:             "https://github.com/lariv-in/lariv/plugins/web_components",
		Dependencies: []core.PluginMeta{
			{
				Name:            "lariv.http_server",
				Version:         "v0.0.1",
				CompilerVersion: runtime.Version(),
				Url:             "https://github.com/lariv-in/lariv/plugins/http_server",
			},
		},
		Provide:  []core.Phase{ProvideWebComponentsPhase{}},
		Register: []core.Phase{RegisterWebComponentsRoutePhase{}},
	}
}
