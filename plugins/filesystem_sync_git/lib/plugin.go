package lib

import (
	"github.com/google/uuid"
	"github.com/lariv-in/lariv/core"
	filesystemlib "github.com/lariv-in/lariv/plugins/filesystem/lib"
	filesystemsynclib "github.com/lariv-in/lariv/plugins/filesystem_sync/lib"
	httpserverlib "github.com/lariv-in/lariv/plugins/http_server/lib"
	codemirrorlib "github.com/lariv-in/lariv/plugins/lariv_codemirror/lib"
	migrationlib "github.com/lariv-in/lariv/plugins/migration/lib"
	pgdblib "github.com/lariv-in/lariv/plugins/pgdb/lib"
	userslib "github.com/lariv-in/lariv/plugins/users/lib"
	webcomponentslib "github.com/lariv-in/lariv/plugins/web_components/lib"
)

// RegisterPhaseMeta identifies the Register phase that installs git-sync routes,
// migration, model, sidebar item, and detail actions.
var RegisterPhaseMeta = core.PhaseMeta{
	Name:        "lariv.filesystem_sync_git.register",
	Version:     "v0.0.1",
	Fingerprint: uuid.MustParse("48b50d0e-2c1a-416e-8108-94d3df5d3eb9"),
	Url:         "https://github.com/lariv-in/lariv/plugins/filesystem_sync_git",
}

// GetPlugin returns the lariv.filesystem_sync_git plugin definition.
func GetPlugin() core.Plugin {
	return core.Plugin{
		Name:        "lariv.filesystem_sync_git",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("8a05652e-a62e-49a9-8a86-846f50b5f079"),
		Url:         "https://github.com/lariv-in/lariv/plugins/filesystem_sync_git",
		Dependencies: []core.PluginMeta{
			meta("lariv.pgdb", "cd31135f-df64-4153-bdba-e6b7046de967", "https://github.com/lariv-in/lariv/plugins/pgdb"),
			meta("lariv.migration", "4cbeb23e-f98f-4e8c-9452-d5fdb8062881", "https://github.com/lariv-in/lariv/plugins/migration"),
			meta("lariv.http_server", "13d02b15-5b90-45f4-9530-8531cd408486", "https://github.com/lariv-in/lariv/plugins/http_server"),
			meta("lariv.web_components", "d9e07f18-cbd7-4018-88a7-45b66b7ff49c", "https://github.com/lariv-in/lariv/plugins/web_components"),
			meta("lariv.codemirror", "d6047760-0819-4294-b095-78bca2edfd61", "https://github.com/lariv-in/lariv/plugins/lariv_codemirror"),
			meta("lariv.users", "7edd2810-b778-4441-84b1-d25c3b25ea47", "https://github.com/lariv-in/lariv/plugins/users"),
			meta("lariv.filesystem", "9d9d86f2-a618-42a3-a86a-f21c0d409fcb", "https://github.com/lariv-in/lariv/plugins/filesystem"),
			meta("lariv.filesystem_sync", "e9a83450-d64f-4115-bd64-046fc216d1ea", "https://github.com/lariv-in/lariv/plugins/filesystem_sync"),
		},
		Register: []core.Phase{
			{
				PhaseInterface: RegisterPhase{},
				PhaseMeta:      RegisterPhaseMeta,
				Dependencies: []core.PhaseMeta{
					pgdblib.ProvidePgDBPhaseMeta,
					migrationlib.ProvideMigrationPhaseMeta,
					httpserverlib.ProvideRoutesPhaseMeta,
					httpserverlib.ProvideHTMLFragsPhaseMeta,
					webcomponentslib.ProvideWebComponentsPhaseMeta,
					codemirrorlib.ProvideCodemirrorPhaseMeta,
					userslib.RegisterPhaseMeta,
					filesystemlib.ProvideFilesystemPhaseMeta,
					filesystemsynclib.RegisterPhaseMeta,
				},
			},
		},
	}
}

func meta(name, fingerprint, url string) core.PluginMeta {
	return core.PluginMeta{
		Name:        name,
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse(fingerprint),
		Url:         url,
	}
}
