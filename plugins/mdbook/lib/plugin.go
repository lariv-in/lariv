package lib

import (
	"github.com/google/uuid"
	"github.com/lariv-in/lariv/core"
	commandslib "github.com/lariv-in/lariv/plugins/commands/lib"
	dashboardlib "github.com/lariv-in/lariv/plugins/dashboard/lib"
	filesystemlib "github.com/lariv-in/lariv/plugins/filesystem/lib"
	filesystemsynclib "github.com/lariv-in/lariv/plugins/filesystem_sync/lib"
	httpserverlib "github.com/lariv-in/lariv/plugins/http_server/lib"
	migrationlib "github.com/lariv-in/lariv/plugins/migration/lib"
	pgdblib "github.com/lariv-in/lariv/plugins/pgdb/lib"
	userslib "github.com/lariv-in/lariv/plugins/users/lib"
	webcomponentslib "github.com/lariv-in/lariv/plugins/web_components/lib"
	websitelib "github.com/lariv-in/lariv/plugins/website/lib"
)

// RegisterPhaseMeta identifies the Register phase that installs mdbook preferences,
// routes, CLI command, serve-startup hook, and dashboard tile.
var RegisterPhaseMeta = core.PhaseMeta{
	Name:        "lariv.mdbook.register",
	Version:     "v0.0.1",
	Fingerprint: uuid.MustParse("00cd88f0-4c2f-4398-8983-51e9df468db9"),
	Url:         "https://github.com/lariv-in/lariv/plugins/mdbook",
}

// GetPlugin returns the lariv.mdbook plugin definition.
func GetPlugin() core.Plugin {
	return core.Plugin{
		Name:        "lariv.mdbook",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("8e21dfcb-1a19-457e-918b-93c0c41143ba"),
		Url:         "https://github.com/lariv-in/lariv/plugins/mdbook",
		Dependencies: []core.PluginMeta{
			meta("lariv.pgdb", "cd31135f-df64-4153-bdba-e6b7046de967", "https://github.com/lariv-in/lariv/plugins/pgdb"),
			meta("lariv.migration", "4cbeb23e-f98f-4e8c-9452-d5fdb8062881", "https://github.com/lariv-in/lariv/plugins/migration"),
			meta("lariv.commands", "ca7b6fc1-8851-4afb-adb1-90b76a3ac672", "https://github.com/lariv-in/lariv/plugins/commands"),
			meta("lariv.http_server", "13d02b15-5b90-45f4-9530-8531cd408486", "https://github.com/lariv-in/lariv/plugins/http_server"),
			meta("lariv.web_components", "d9e07f18-cbd7-4018-88a7-45b66b7ff49c", "https://github.com/lariv-in/lariv/plugins/web_components"),
			meta("lariv.users", "7edd2810-b778-4441-84b1-d25c3b25ea47", "https://github.com/lariv-in/lariv/plugins/users"),
			meta("lariv.dashboard", "cd33d91e-9170-4796-9cd0-7f71a9b6dd3e", "https://github.com/lariv-in/lariv/plugins/dashboard"),
			meta("lariv.filesystem", "9d9d86f2-a618-42a3-a86a-f21c0d409fcb", "https://github.com/lariv-in/lariv/plugins/filesystem"),
			meta("lariv.filesystem_sync", "e9a83450-d64f-4115-bd64-046fc216d1ea", "https://github.com/lariv-in/lariv/plugins/filesystem_sync"),
			meta("lariv.website", "e4cf284a-e717-4ae0-8f84-6eff367b317d", "https://github.com/lariv-in/lariv/plugins/website"),
			meta("lariv.mdbook_builder", "66b16c4c-f766-4b26-878e-262598397a4c", "https://github.com/lariv-in/lariv/plugins/lariv_mdbook"),
		},
		Register: []core.Phase{
			{
				PhaseInterface: RegisterPhase{},
				PhaseMeta:      RegisterPhaseMeta,
				Dependencies: []core.PhaseMeta{
					pgdblib.ProvidePgDBPhaseMeta,
					migrationlib.ProvideMigrationPhaseMeta,
					commandslib.ProvideCommandsPhaseMeta,
					httpserverlib.ProvideRoutesPhaseMeta,
					httpserverlib.ProvideHTMLFragsPhaseMeta,
					webcomponentslib.ProvideWebComponentsPhaseMeta,
					userslib.RegisterPhaseMeta,
					dashboardlib.ProvideAppsPhaseMeta,
					filesystemlib.ProvideFilesystemPhaseMeta,
					filesystemsynclib.RegisterPhaseMeta,
					websitelib.ProvideWebsitePhaseMeta,
					websitelib.RegisterPhaseMeta,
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
