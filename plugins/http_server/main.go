package main

import (
	"runtime"

	"github.com/google/uuid"
	"github.com/lariv-in/lariv/core"
)

func GetPlugin() core.Plugin {
	return core.Plugin{
		Name:            "lariv.http_server",
		Version:         "v0.0.1",
		CompilerVersion: runtime.Version(),
		Fingerprint:     uuid.MustParse("13d02b15-5b90-45f4-9530-8531cd408486"),
		Url:             "https://github.com/lariv-in/lariv/plugins/http_server",
		Dependencies: []core.PluginMeta{
			{
				Name:            "lariv.html_template",
				Version:         "v0.0.1",
				CompilerVersion: runtime.Version(),
				Fingerprint:     uuid.MustParse("69594f49-91ea-45f2-8a28-a11051d81810"),
				Url:             "https://github.com/lariv-in/lariv/plugins/html_template",
			},
			{
				Name:            "lariv.config",
				Version:         "v0.0.1",
				CompilerVersion: runtime.Version(),
				Fingerprint:     uuid.MustParse("8f8349e5-1d0e-4265-86b9-1ae4db49919d"),
				Url:             "https://github.com/lariv-in/lariv/plugins/config",
			},
			{
				Name:            "lariv.commands",
				Version:         "v0.0.1",
				CompilerVersion: runtime.Version(),
				Fingerprint:     uuid.MustParse("ca7b6fc1-8851-4afb-adb1-90b76a3ac672"),
				Url:             "https://github.com/lariv-in/lariv/plugins/commands",
			},
		},
		Provide:  []core.Phase{ProvideRoutesPhase{}, ProvideHTMLFragsPhase{}},
		Register: []core.Phase{RegisterConfigPhase{}, RegisterServeCommandPhase{}},
	}
}
