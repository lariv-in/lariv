// Package lib is the lariv.commands plugin. It owns the shared Cobra command
// registry on the *core.App bus and executes the root "lariv" CLI command
// during the Run stage.
//
// Bus keys published by this plugin:
//
//	commands  *map[string]*cobra.Command: subcommand name -> Cobra command.
//	          Created in ProvideCommandsPhase.Begin, populated by plugins via
//	          Register, executed in RunCommandsPhase.Begin, and deleted in
//	          ProvideCommandsPhase.End.
package lib

import (
	"github.com/google/uuid"
	"github.com/lariv-in/lariv/core"
	configlib "github.com/lariv-in/lariv/plugins/config/lib"
	migrationlib "github.com/lariv-in/lariv/plugins/migration/lib"
	pgdblib "github.com/lariv-in/lariv/plugins/pgdb/lib"
)

var (
	// ProvideCommandsPhaseMeta identifies the Provide phase that allocates the
	// ("commands") Cobra command registry on the App bus.
	ProvideCommandsPhaseMeta = core.PhaseMeta{
		Name:        "lariv.commands.provide",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("3c5de7a4-7616-4eeb-8249-8e17046c58e7"),
		Url:         "https://github.com/lariv-in/lariv/plugins/commands",
	}
	// RunCommandsPhaseMeta identifies the Run phase that attaches registered
	// subcommands to the root "lariv" Cobra command and calls Execute.
	RunCommandsPhaseMeta = core.PhaseMeta{
		Name:        "lariv.commands.run",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("0625cb2b-bf21-43c0-b5d2-c49731e4575e"),
		Url:         "https://github.com/lariv-in/lariv/plugins/commands",
	}
)

// GetPlugin returns the lariv.commands plugin definition.
// It depends on lariv.config and orders RunCommandsPhase optionally After
// lariv.pgdb's connection initialization and lariv.migration's runner so
// database-free applications can still execute CLI commands.
func GetPlugin() core.Plugin {
	return core.Plugin{
		Name:        "lariv.commands",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("ca7b6fc1-8851-4afb-adb1-90b76a3ac672"),
		Url:         "https://github.com/lariv-in/lariv/plugins/commands",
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
				},
				// Commands run after the database is up and migrated, when those plugins
				// are installed. An app without a database does not need them.
				After: []core.PhaseMeta{
					pgdblib.InitialiseDatabaseConnectionMeta,
					migrationlib.RunMigrationsPhaseMeta,
				},
			},
		},
	}
}
