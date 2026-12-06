package lib

import (
	"runtime"

	"github.com/google/uuid"
	"github.com/lariv-in/lariv/core"
	pgdblib "github.com/lariv-in/lariv/plugins/pgdb/lib"
)

var (
	ProvideMigrationPhaseMeta = core.PhaseMeta{
		Name:        "lariv.migration.provide",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("c4fab28f-d0ec-437b-9490-e8a028efdb45"),
		Url:         "https://github.com/lariv-in/lariv/plugins/migration",
	}
	RunMigrationsPhaseMeta = core.PhaseMeta{
		Name:        "lariv.migration.run",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("5d56cd18-ae74-4e04-ac4e-430c08a7d607"),
		Url:         "https://github.com/lariv-in/lariv/plugins/migration",
	}
)

func GetPlugin() core.Plugin {
	return core.Plugin{
		Name:            "lariv.migration",
		Version:         "v0.0.1",
		CompilerVersion: runtime.Version(),
		Fingerprint:     uuid.MustParse("4cbeb23e-f98f-4e8c-9452-d5fdb8062881"),
		Url:             "https://github.com/lariv-in/lariv/plugins/migration",
		Dependencies: []core.PluginMeta{
			{
				Name:            "lariv.pgdb",
				Version:         "v0.0.1",
				CompilerVersion: runtime.Version(),
				Fingerprint:     uuid.MustParse("cd31135f-df64-4153-bdba-e6b7046de967"),
				Url:             "https://github.com/lariv-in/lariv/plugins/pgdb",
			},
		},
		Provide: []core.Phase{
			{
				PhaseInterface: ProvideMigrationPhase{},
				PhaseMeta:      ProvideMigrationPhaseMeta,
			},
		},
		Run: []core.Phase{
			{
				PhaseInterface: RunMigrationsPhase{},
				PhaseMeta:      RunMigrationsPhaseMeta,
				Dependencies: []core.PhaseMeta{
					ProvideMigrationPhaseMeta,
					pgdblib.InitialiseDatabaseConnectionMeta,
				},
			},
		},
	}
}
