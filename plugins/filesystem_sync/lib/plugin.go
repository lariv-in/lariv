package lib

import (
	"runtime"

	"github.com/google/uuid"
	"github.com/lariv-in/lariv/core"
	filesystemlib "github.com/lariv-in/lariv/plugins/filesystem/lib"
	pgdblib "github.com/lariv-in/lariv/plugins/pgdb/lib"
	userslib "github.com/lariv-in/lariv/plugins/users/lib"
)

var RegisterPhaseMeta = core.PhaseMeta{
	Name:        "lariv.filesystem_sync.register",
	Version:     "v0.0.1",
	Fingerprint: uuid.MustParse("8627385d-f6e1-4719-a5d0-152da5a1b9d1"),
	Url:         "https://github.com/lariv-in/lariv/plugins/filesystem_sync",
}

func GetPlugin() core.Plugin {
	return core.Plugin{
		Name:            "lariv.filesystem_sync",
		Version:         "v0.0.1",
		CompilerVersion: runtime.Version(),
		Fingerprint:     uuid.MustParse("e9a83450-d64f-4115-bd64-046fc216d1ea"),
		Url:             "https://github.com/lariv-in/lariv/plugins/filesystem_sync",
		Dependencies: []core.PluginMeta{
			{
				Name:            "lariv.html_template",
				Version:         "v0.0.1",
				CompilerVersion: runtime.Version(),
				Fingerprint:     uuid.MustParse("69594f49-91ea-45f2-8a28-a11051d81810"),
				Url:             "https://github.com/lariv-in/lariv/plugins/html_template",
			},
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
			{
				Name:            "lariv.users",
				Version:         "v0.0.1",
				CompilerVersion: runtime.Version(),
				Fingerprint:     uuid.MustParse("7edd2810-b778-4441-84b1-d25c3b25ea47"),
				Url:             "https://github.com/lariv-in/lariv/plugins/users",
			},
		},
		Register: []core.Phase{
			{
				PhaseInterface: RegisterPhase{},
				PhaseMeta:      RegisterPhaseMeta,
				Dependencies: []core.PhaseMeta{
					pgdblib.ProvidePgDBPhaseMeta,
					filesystemlib.ProvideFilesystemPhaseMeta,
					userslib.RegisterPhaseMeta,
				},
			},
		},
	}
}
