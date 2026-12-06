package lib

import (
	"runtime"

	"github.com/google/uuid"
	"github.com/lariv-in/lariv/core"
	configlib "github.com/lariv-in/lariv/plugins/config/lib"
	dashboardlib "github.com/lariv-in/lariv/plugins/dashboard/lib"
	httpserverlib "github.com/lariv-in/lariv/plugins/http_server/lib"
	codemirrorlib "github.com/lariv-in/lariv/plugins/lariv_codemirror/lib"
	typstlib "github.com/lariv-in/lariv/plugins/lariv_typst/lib"
	migrationlib "github.com/lariv-in/lariv/plugins/migration/lib"
	pgdblib "github.com/lariv-in/lariv/plugins/pgdb/lib"
	userslib "github.com/lariv-in/lariv/plugins/users/lib"
	webcomponentslib "github.com/lariv-in/lariv/plugins/web_components/lib"
)

var (
	ProvideFilesystemPhaseMeta = core.PhaseMeta{
		Name:        "lariv.filesystem.provide",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("75140ec7-2c90-41a7-8dc5-e54d1c3e5392"),
		Url:         "https://github.com/lariv-in/lariv/plugins/filesystem",
	}
	RegisterPhaseMeta = core.PhaseMeta{
		Name:        "lariv.filesystem.register",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("1d68a5c0-a1c0-4c81-8026-899dce58c1c3"),
		Url:         "https://github.com/lariv-in/lariv/plugins/filesystem",
	}
)

func GetPlugin() core.Plugin {
	return core.Plugin{
		Name:            "lariv.filesystem",
		Version:         "v0.0.1",
		CompilerVersion: runtime.Version(),
		Fingerprint:     uuid.MustParse("9d9d86f2-a618-42a3-a86a-f21c0d409fcb"),
		Url:             "https://github.com/lariv-in/lariv/plugins/filesystem",
		Dependencies: []core.PluginMeta{
			{
				Name:            "lariv.html_template",
				Version:         "v0.0.1",
				CompilerVersion: runtime.Version(),
				Fingerprint:     uuid.MustParse("69594f49-91ea-45f2-8a28-a11051d81810"),
				Url:             "https://github.com/lariv-in/lariv/plugins/html_template",
			},
			{
				Name:            "lariv.net_rpc",
				Version:         "v0.0.1",
				CompilerVersion: runtime.Version(),
				Fingerprint:     uuid.MustParse("faf3d80d-aacd-476f-a7fb-fba8b870069a"),
				Url:             "https://github.com/lariv-in/lariv/plugins/net_rpc",
			},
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
			{
				Name:            "lariv.http_server",
				Version:         "v0.0.1",
				CompilerVersion: runtime.Version(),
				Fingerprint:     uuid.MustParse("13d02b15-5b90-45f4-9530-8531cd408486"),
				Url:             "https://github.com/lariv-in/lariv/plugins/http_server",
			},
			{
				Name:            "lariv.web_components",
				Version:         "v0.0.1",
				CompilerVersion: runtime.Version(),
				Fingerprint:     uuid.MustParse("d9e07f18-cbd7-4018-88a7-45b66b7ff49c"),
				Url:             "https://github.com/lariv-in/lariv/plugins/web_components",
			},
			{
				Name:            "lariv.users",
				Version:         "v0.0.1",
				CompilerVersion: runtime.Version(),
				Fingerprint:     uuid.MustParse("7edd2810-b778-4441-84b1-d25c3b25ea47"),
				Url:             "https://github.com/lariv-in/lariv/plugins/users",
			},
			{
				Name:            "lariv.dashboard",
				Version:         "v0.0.1",
				CompilerVersion: runtime.Version(),
				Fingerprint:     uuid.MustParse("cd33d91e-9170-4796-9cd0-7f71a9b6dd3e"),
				Url:             "https://github.com/lariv-in/lariv/plugins/dashboard",
			},
			{
				Name:            "lariv.typst",
				Version:         "v0.0.1",
				CompilerVersion: runtime.Version(),
				Fingerprint:     uuid.MustParse("577a6b92-f242-4cc7-a70f-76b7a5a428bf"),
				Url:             "https://github.com/lariv-in/lariv/plugins/lariv_typst",
			},
			{
				Name:            "lariv.codemirror",
				Version:         "v0.0.1",
				CompilerVersion: runtime.Version(),
				Fingerprint:     uuid.MustParse("d6047760-0819-4294-b095-78bca2edfd61"),
				Url:             "https://github.com/lariv-in/lariv/plugins/lariv_codemirror",
			},
		},
		Provide: []core.Phase{
			{
				PhaseInterface: ProvideFilesystemPhase{},
				PhaseMeta:      ProvideFilesystemPhaseMeta,
			},
		},
		Register: []core.Phase{
			{
				PhaseInterface: RegisterPhase{},
				PhaseMeta:      RegisterPhaseMeta,
				Dependencies: []core.PhaseMeta{
					ProvideFilesystemPhaseMeta,
					configlib.ProvideConfigPhaseMeta,
					pgdblib.ProvidePgDBPhaseMeta,
					migrationlib.ProvideMigrationPhaseMeta,
					httpserverlib.ProvideRoutesPhaseMeta,
					httpserverlib.ProvideHTMLFragsPhaseMeta,
					webcomponentslib.ProvideWebComponentsPhaseMeta,
					userslib.RegisterPhaseMeta,
					dashboardlib.ProvideAppsPhaseMeta,
					typstlib.RegisterTypstRoutePhaseMeta,
					typstlib.RegisterTypstComponentPhaseMeta,
					codemirrorlib.ProvideCodemirrorPhaseMeta,
				},
			},
		},
	}
}
