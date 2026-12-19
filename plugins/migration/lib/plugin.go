// Package lib is the lariv.migration plugin. It maintains an ordered registry
// of per-plugin PostgreSQL migrations and post-migration hooks on the
// *core.App bus, applying each plugin's migrations inside its own schema.
//
// Bus keys published by this plugin:
//
//	migrations       *Registry: plugin migrations in registration order.
//	                 Created in ProvideMigrationPhase.Begin and popped in
//	                 RunMigrationsPhase.Begin.
//	migration.after  *map[string]any: hook key -> AfterHook. Created in
//	                 ProvideMigrationPhase.Begin, popped in
//	                 RunMigrationsPhase.Begin, and deleted via "migration" in
//	                 ProvideMigrationPhase.End.
package lib

import (
	"github.com/google/uuid"
	"github.com/lariv-in/lariv/core"
	pgdblib "github.com/lariv-in/lariv/plugins/pgdb/lib"
)

var (
	// ProvideMigrationPhaseMeta identifies the Provide phase that allocates the
	// ("migrations") registry and ("migration", "after") hook map on the bus.
	ProvideMigrationPhaseMeta = core.PhaseMeta{
		Name:        "lariv.migration.provide",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("c4fab28f-d0ec-437b-9490-e8a028efdb45"),
		Url:         "https://github.com/lariv-in/lariv/plugins/migration",
	}
	// RunMigrationsPhaseMeta identifies the Run phase that applies pending
	// plugin migrations and executes post-migration AfterHooks in key order.
	RunMigrationsPhaseMeta = core.PhaseMeta{
		Name:        "lariv.migration.run",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("5d56cd18-ae74-4e04-ac4e-430c08a7d607"),
		Url:         "https://github.com/lariv-in/lariv/plugins/migration",
	}
)

// GetPlugin returns the lariv.migration plugin definition.
// It depends on lariv.pgdb and orders RunMigrationsPhase after both
// ProvideMigrationPhase and pgdb.InitialiseDatabaseConnectionMeta.
func GetPlugin() core.Plugin {
	return core.Plugin{
		Name:        "lariv.migration",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("4cbeb23e-f98f-4e8c-9452-d5fdb8062881"),
		Url:         "https://github.com/lariv-in/lariv/plugins/migration",
		Dependencies: []core.PluginMeta{
			{
				Name:        "lariv.pgdb",
				Version:     "v0.0.1",
				Fingerprint: uuid.MustParse("cd31135f-df64-4153-bdba-e6b7046de967"),
				Url:         "https://github.com/lariv-in/lariv/plugins/pgdb",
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
