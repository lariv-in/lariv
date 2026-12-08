package lib

import (
	"runtime"

	"github.com/google/uuid"
	"github.com/lariv-in/lariv/core"
	filesystemlib "github.com/lariv-in/lariv/plugins/filesystem/lib"
	hrlib "github.com/lariv-in/lariv/plugins/hr/lib"
	httpserverlib "github.com/lariv-in/lariv/plugins/http_server/lib"
	larivcodemirrorlib "github.com/lariv-in/lariv/plugins/lariv_codemirror/lib"
	larivqrcodejslib "github.com/lariv-in/lariv/plugins/lariv_qrcodejs/lib"
	larivtypstlib "github.com/lariv-in/lariv/plugins/lariv_typst/lib"
	migrationlib "github.com/lariv-in/lariv/plugins/migration/lib"
	pgdblib "github.com/lariv-in/lariv/plugins/pgdb/lib"
	userslib "github.com/lariv-in/lariv/plugins/users/lib"
	webcomponentslib "github.com/lariv-in/lariv/plugins/web_components/lib"
)

var (
	ProvidePhaseMeta = core.PhaseMeta{
		Name:        "lariv.hr_id_cards.provide",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("8f3b2a10-5c4d-4e9f-a1b2-3c4d5e6f7a8b"),
		Url:         "https://github.com/lariv-in/lariv/plugins/hr_id_cards",
	}
	RegisterPhaseMeta = core.PhaseMeta{
		Name:        "lariv.hr_id_cards.register",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("46ee1614-0553-4628-9ae0-fbf0d8037179"),
		Url:         "https://github.com/lariv-in/lariv/plugins/hr_id_cards",
	}
)

func GetPlugin() core.Plugin {
	return core.Plugin{
		Name:            "lariv.hr_id_cards",
		Version:         "v0.0.1",
		CompilerVersion: runtime.Version(),
		Fingerprint:     uuid.MustParse("4c9b2e8e-6f4a-4e2c-9a1e-8c7b6d5e4f3a"),
		Url:             "https://github.com/lariv-in/lariv/plugins/hr_id_cards",
		Dependencies: []core.PluginMeta{
			meta("lariv.html_template", "69594f49-91ea-45f2-8a28-a11051d81810", "https://github.com/lariv-in/lariv/plugins/html_template"),
			meta("lariv.pgdb", "cd31135f-df64-4153-bdba-e6b7046de967", "https://github.com/lariv-in/lariv/plugins/pgdb"),
			meta("lariv.migration", "4cbeb23e-f98f-4e8c-9452-d5fdb8062881", "https://github.com/lariv-in/lariv/plugins/migration"),
			meta("lariv.http_server", "13d02b15-5b90-45f4-9530-8531cd408486", "https://github.com/lariv-in/lariv/plugins/http_server"),
			meta("lariv.web_components", "d9e07f18-cbd7-4018-88a7-45b66b7ff49c", "https://github.com/lariv-in/lariv/plugins/web_components"),
			meta("lariv.users", "7edd2810-b778-4441-84b1-d25c3b25ea47", "https://github.com/lariv-in/lariv/plugins/users"),
			meta("lariv.hr", "d8021f80-2c78-4979-b5a1-716ab84d74f1", "https://github.com/lariv-in/lariv/plugins/hr"),
			meta("lariv.filesystem", "9d9d86f2-a618-42a3-a86a-f21c0d409fcb", "https://github.com/lariv-in/lariv/plugins/filesystem"),
			meta("lariv.codemirror", "d6047760-0819-4294-b095-78bca2edfd61", "https://github.com/lariv-in/lariv/plugins/lariv_codemirror"),
			meta("lariv.typst", "577a6b92-f242-4cc7-a70f-76b7a5a428bf", "https://github.com/lariv-in/lariv/plugins/lariv_typst"),
			meta("lariv.qrcodejs", "8b3f2c1a-7d4e-4b9a-9c2d-1e6f5a4b3c2d", "https://github.com/lariv-in/lariv/plugins/lariv_qrcodejs"),
		},
		Provide: []core.Phase{
			{
				PhaseInterface: ProvidePhase{},
				PhaseMeta:      ProvidePhaseMeta,
			},
		},
		Register: []core.Phase{
			{
				PhaseInterface: RegisterPhase{},
				PhaseMeta:      RegisterPhaseMeta,
				Dependencies: []core.PhaseMeta{
					ProvidePhaseMeta,
					pgdblib.ProvidePgDBPhaseMeta,
					pgdblib.RegisterPgDBConfigPhaseMeta,
					migrationlib.ProvideMigrationPhaseMeta,
					httpserverlib.ProvideRoutesPhaseMeta,
					httpserverlib.ProvideHTMLFragsPhaseMeta,
					webcomponentslib.ProvideWebComponentsPhaseMeta,
					webcomponentslib.RegisterWebComponentsRoutePhaseMeta,
					userslib.RegisterPhaseMeta,
					hrlib.ProvidePhaseMeta,
					hrlib.RegisterPhaseMeta,
					filesystemlib.ProvideFilesystemPhaseMeta,
					filesystemlib.RegisterPhaseMeta,
					larivcodemirrorlib.ProvideCodemirrorPhaseMeta,
					larivcodemirrorlib.RegisterCodemirrorPhaseMeta,
					larivtypstlib.RegisterTypstRoutePhaseMeta,
					larivtypstlib.RegisterTypstComponentPhaseMeta,
					larivqrcodejslib.RegisterPhaseMeta,
				},
			},
		},
	}
}

func meta(name, fingerprint, url string) core.PluginMeta {
	return core.PluginMeta{
		Name:            name,
		Version:         "v0.0.1",
		CompilerVersion: runtime.Version(),
		Fingerprint:     uuid.MustParse(fingerprint),
		Url:             url,
	}
}
