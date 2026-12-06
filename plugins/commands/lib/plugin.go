package lib

import (
	"runtime"

	"github.com/google/uuid"
	"github.com/lariv-in/lariv/core"
	configlib "github.com/lariv-in/lariv/plugins/config/lib"
	migrationlib "github.com/lariv-in/lariv/plugins/migration/lib"
	pgdblib "github.com/lariv-in/lariv/plugins/pgdb/lib"
)

var (
	ProvideCommandsPhaseMeta = core.PhaseMeta{
		Name:        "lariv.commands.provide",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("3c5de7a4-7616-4eeb-8249-8e17046c58e7"),
		Url:         "https://github.com/lariv-in/lariv/plugins/commands",
	}
	RunCommandsPhaseMeta = core.PhaseMeta{
		Name:        "lariv.commands.run",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("0625cb2b-bf21-43c0-b5d2-c49731e4575e"),
		Url:         "https://github.com/lariv-in/lariv/plugins/commands",
	}
)

func GetPlugin() core.Plugin {
	return core.Plugin{
		Name:            "lariv.commands",
		Version:         "v0.0.1",
		CompilerVersion: runtime.Version(),
		Fingerprint:     uuid.MustParse("ca7b6fc1-8851-4afb-adb1-90b76a3ac672"),
		Url:             "https://github.com/lariv-in/lariv/plugins/commands",
		Dependencies: []core.PluginMeta{
			{
				Name:            "lariv.config",
				Version:         "v0.0.1",
				CompilerVersion: runtime.Version(),
				Fingerprint:     uuid.MustParse("8f8349e5-1d0e-4265-86b9-1ae4db49919d"),
				Url:             "https://github.com/lariv-in/lariv/plugins/config",
			},
			{
				Name:            "lariv.pgdb",
				Version:         "v0.0.1",
				CompilerVersion: runtime.Version(),
				Fingerprint:     uuid.MustParse("cd31135f-df64-4153-bdba-e6b7046de967"),
				Url:             "https://github.com/lariv-in/lariv/plugins/pgdb",
			},
			{
				Name:            "lariv.migration",
				Version:         "v0.0.1",
				CompilerVersion: runtime.Version(),
				Fingerprint:     uuid.MustParse("4cbeb23e-f98f-4e8c-9452-d5fdb8062881"),
				Url:             "https://github.com/lariv-in/lariv/plugins/migration",
			},
		},
		Provide: []core.Phase{
			{
				PhaseInterface: ProvideCommandsPhase{},
				PhaseMeta:      ProvideCommandsPhaseMeta,
			},
		},
		Run: []core.Phase{
			{
				PhaseInterface: RunCommandsPhase{},
				PhaseMeta:      RunCommandsPhaseMeta,
				Dependencies: []core.PhaseMeta{
					ProvideCommandsPhaseMeta,
					configlib.ParseConfigPhaseMeta,
					pgdblib.InitialiseDatabaseConnectionMeta,
					migrationlib.RunMigrationsPhaseMeta,
				},
			},
		},
	}
}
