// Package lib is the lariv.pgdb plugin. It manages the shared PostgreSQL
// connection pool (pgxpool.Pool), provides a typed SQL query builder with
// relation joins and expression predicates, compiles Lucene search queries into
// PostgreSQL predicates (including pg_trgm similarity, JSONPath, relation
// EXISTS, and Go-evaluated computed fields), and supplies domain value types
// (BinarySize, PhoneNumber).
//
// Bus keys owned or populated by this plugin:
//
//	pgdb.prepare_conn  *map[string]any: hook key -> PrepareConnHook. Created in
//	                   Provide, read once (sorted by key) when InitialiseDatabaseConnection
//	                   builds the pgxpool.Pool in Run, and deleted in Provide's End.
//	config.pgdb        *PgDBConfig: registered in Register for lariv.config to populate
//	                   from the [pgdb] TOML section before Run.
//	db.pg              *pgxpool.Pool: published in Run by InitialiseDatabaseConnection
//	                   and popped/closed in its End.
package lib

import (
	"github.com/google/uuid"
	"github.com/lariv-in/lariv/core"
	configlib "github.com/lariv-in/lariv/plugins/config/lib"
)

var (
	// ProvidePgDBPhaseMeta identifies the Provide phase that initializes the
	// pgdb.prepare_conn hook map on the App bus.
	ProvidePgDBPhaseMeta = core.PhaseMeta{
		Name:        "lariv.pgdb.provide",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("ce06de02-b6cf-4d83-97bf-35162220ebff"),
		Url:         "https://github.com/lariv-in/lariv/plugins/pgdb",
	}
	// RegisterPgDBConfigPhaseMeta identifies the Register phase that attaches
	// *PgDBConfig at ("config", "pgdb") for lariv.config to decode into.
	RegisterPgDBConfigPhaseMeta = core.PhaseMeta{
		Name:        "lariv.pgdb.register_config",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("b6660380-7090-46a7-92ea-312b24858152"),
		Url:         "https://github.com/lariv-in/lariv/plugins/pgdb",
	}
	// InitialiseDatabaseConnectionMeta identifies the Run phase that validates
	// PgDBConfig, creates the pgxpool.Pool with registered PrepareConn hooks,
	// ensures public.natural_sort exists, and stores the pool at ("db", "pg").
	InitialiseDatabaseConnectionMeta = core.PhaseMeta{
		Name:        "lariv.pgdb.init_db",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("bb737b2d-ad94-4ba2-b37d-d2aecc6788c9"),
		Url:         "https://github.com/lariv-in/lariv/plugins/pgdb",
	}
)

// GetPlugin returns the lariv.pgdb plugin definition, declaring its dependency
// on lariv.config and registering its Provide, Register, and Run phases.
func GetPlugin() core.Plugin {
	return core.Plugin{
		Name:        "lariv.pgdb",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("cd31135f-df64-4153-bdba-e6b7046de967"),
		Url:         "https://github.com/lariv-in/lariv/plugins/pgdb",
		Dependencies: []core.PluginMeta{
			{
				Name:        "lariv.config",
				Version:     "v0.0.1",
				Fingerprint: uuid.MustParse("8f8349e5-1d0e-4265-86b9-1ae4db49919d"),
				Url:         "https://github.com/lariv-in/lariv/plugins/config",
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
