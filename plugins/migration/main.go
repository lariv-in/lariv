package main

import (
	"runtime"

	"github.com/lariv-in/lariv/core"
)

func GetPlugin() core.Plugin {
	return core.Plugin{
		Name:            "lariv.migration",
		Version:         "v0.0.1",
		CompilerVersion: runtime.Version(),
		Url:             "https://github.com/lariv-in/lariv/plugins/migration",
		Dependencies: []core.PluginMeta{
			{
				Name:            "lariv.pgdb",
				Version:         "v0.0.1",
				CompilerVersion: runtime.Version(),
				Url:             "https://github.com/lariv-in/lariv/plugins/pgdb",
			},
		},
		Provide: []core.Phase{ProvideMigrationPhase{}},
		Run:     []core.Phase{RunMigrationsPhase{}},
	}
}
