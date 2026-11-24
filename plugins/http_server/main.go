package main

import (
	"runtime"

	"github.com/lariv-in/lariv/core"
)

func GetPlugin() core.Plugin {
	return core.Plugin{
		Name:            "lariv.http_server",
		Version:         "v0.0.1",
		CompilerVersion: runtime.Version(),
		Url:             "https://github.com/lariv-in/lariv/plugins/http_server",
		Dependencies: []core.PluginMeta{
			{
				Name:            "lariv.config",
				Version:         "v0.0.1",
				CompilerVersion: runtime.Version(),
				Url:             "https://github.com/lariv-in/lariv/plugins/config",
			},
			{
				Name:            "lariv.commands",
				Version:         "v0.0.1",
				CompilerVersion: runtime.Version(),
				Url:             "https://github.com/lariv-in/lariv/plugins/commands",
			},
		},
		Provide:  []core.Phase{ProvideRoutesPhase{}, ProvideHTMLFragsPhase{}},
		Register: []core.Phase{RegisterConfigPhase{}, RegisterServeCommandPhase{}},
	}
}
