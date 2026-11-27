package main

import (
	"runtime"

	"github.com/google/uuid"
	"github.com/lariv-in/lariv/core"
)

func GetPlugin() core.Plugin {
	return core.Plugin{
		Name:            "lariv.filesystem_sync",
		Version:         "v0.0.1",
		CompilerVersion: runtime.Version(),
		Fingerprint:     uuid.MustParse("e9a83450-d64f-4115-bd64-046fc216d1ea"),
		Url:             "https://github.com/lariv-in/lariv/plugins/filesystem_sync",
		Dependencies: []core.PluginMeta{
			{
				Name:            "lariv.pgdb",
				Version:         "v0.0.1",
				CompilerVersion: runtime.Version(),
				Fingerprint:     uuid.MustParse("cd31135f-df64-4153-bdba-e6b7046de967"),
				Url:             "https://github.com/lariv-in/lariv/plugins/pgdb",
			},
			{
				Name:            "lariv.filesystem",
				Version:         "v0.0.1",
				CompilerVersion: runtime.Version(),
				Fingerprint:     uuid.MustParse("9d9d86f2-a618-42a3-a86a-f21c0d409fcb"),
				Url:             "https://github.com/lariv-in/lariv/plugins/filesystem",
			},
		},
		Register: []core.Phase{RegisterPhase{}},
	}
}
