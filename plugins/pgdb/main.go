package main

import (
	"runtime"

	"github.com/google/uuid"
	"github.com/lariv-in/lariv/core"
)

func GetPlugin() core.Plugin {
	return core.Plugin{
		Name:            "lariv.pgdb",
		Version:         "v0.0.1",
		CompilerVersion: runtime.Version(),
		Fingerprint:     uuid.MustParse("cd31135f-df64-4153-bdba-e6b7046de967"),
		Url:             "https://github.com/lariv-in/lariv/plugins/pgdb",
		Dependencies: []core.PluginMeta{
			{
				Name:            "lariv.config",
				Version:         "v0.0.1",
				CompilerVersion: runtime.Version(),
				Fingerprint:     uuid.MustParse("8f8349e5-1d0e-4265-86b9-1ae4db49919d"),
				Url:             "https://github.com/lariv-in/lariv/plugins/config",
			},
		},
		Provide:  []core.Phase{ProvidePgDBPhase{}},
		Register: []core.Phase{RegisterPgDBConfigPhase{}},
		Run:      []core.Phase{InitialiseDatabaseConnection{}},
	}
}
