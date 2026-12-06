package lib

import (
	"runtime"

	"github.com/google/uuid"
	"github.com/lariv-in/lariv/core"
	configlib "github.com/lariv-in/lariv/plugins/config/lib"
)

var (
	ProvidePgDBPhaseMeta = core.PhaseMeta{
		Name:        "lariv.pgdb.provide",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("ce06de02-b6cf-4d83-97bf-35162220ebff"),
		Url:         "https://github.com/lariv-in/lariv/plugins/pgdb",
	}
	RegisterPgDBConfigPhaseMeta = core.PhaseMeta{
		Name:        "lariv.pgdb.register_config",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("b6660380-7090-46a7-92ea-312b24858152"),
		Url:         "https://github.com/lariv-in/lariv/plugins/pgdb",
	}
	InitialiseDatabaseConnectionMeta = core.PhaseMeta{
		Name:        "lariv.pgdb.init_db",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("bb737b2d-ad94-4ba2-b37d-d2aecc6788c9"),
		Url:         "https://github.com/lariv-in/lariv/plugins/pgdb",
	}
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
		Provide: []core.Phase{
			{
				PhaseInterface: ProvidePgDBPhase{},
				PhaseMeta:      ProvidePgDBPhaseMeta,
			},
		},
		Register: []core.Phase{
			{
				PhaseInterface: RegisterPgDBConfigPhase{},
				PhaseMeta:      RegisterPgDBConfigPhaseMeta,
				Dependencies:   []core.PhaseMeta{configlib.ProvideConfigPhaseMeta},
			},
		},
		Run: []core.Phase{
			{
				PhaseInterface: InitialiseDatabaseConnection{},
				PhaseMeta:      InitialiseDatabaseConnectionMeta,
				Dependencies: []core.PhaseMeta{
					ProvidePgDBPhaseMeta,
					RegisterPgDBConfigPhaseMeta,
					configlib.ParseConfigPhaseMeta,
				},
			},
		},
	}
}
