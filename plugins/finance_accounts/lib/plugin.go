package lib

import (
	"runtime"

	"github.com/google/uuid"
	"github.com/lariv-in/lariv/core"
	dashboardlib "github.com/lariv-in/lariv/plugins/dashboard/lib"
	filesystemlib "github.com/lariv-in/lariv/plugins/filesystem/lib"
	httpserverlib "github.com/lariv-in/lariv/plugins/http_server/lib"
	larivcodemirrorlib "github.com/lariv-in/lariv/plugins/lariv_codemirror/lib"
	migrationlib "github.com/lariv-in/lariv/plugins/migration/lib"
	pgdblib "github.com/lariv-in/lariv/plugins/pgdb/lib"
	userslib "github.com/lariv-in/lariv/plugins/users/lib"
	webcomponentslib "github.com/lariv-in/lariv/plugins/web_components/lib"
)

var (
	ProvidePhaseMeta = core.PhaseMeta{
		Name:        "lariv.finance_accounts.provide",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("8eeefc10-4ac6-4c30-8eda-2d160d1c4d6d"),
		Url:         "https://github.com/lariv-in/lariv/plugins/finance_accounts",
	}
	RegisterPhaseMeta = core.PhaseMeta{
		Name:        "lariv.finance_accounts.register",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("716fc832-5ab8-4cfe-ad83-39c7b189bb55"),
		Url:         "https://github.com/lariv-in/lariv/plugins/finance_accounts",
	}
)

func GetPlugin() core.Plugin {
	return core.Plugin{
		Name:            "lariv.finance_accounts",
		Version:         "v0.0.1",
		CompilerVersion: runtime.Version(),
		Fingerprint:     uuid.MustParse("aead75db-d96a-4b23-aa6b-258a52e758b9"),
		Url:             "https://github.com/lariv-in/lariv/plugins/finance_accounts",
		Dependencies: []core.PluginMeta{
			{
				Name:            "lariv.html_template",
				Version:         "v0.0.1",
				CompilerVersion: runtime.Version(),
				Fingerprint:     uuid.MustParse("69594f49-91ea-45f2-8a28-a11051d81810"),
				Url:             "https://github.com/lariv-in/lariv/plugins/html_template",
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
				Name:            "lariv.filesystem",
				Version:         "v0.0.1",
				CompilerVersion: runtime.Version(),
				Fingerprint:     uuid.MustParse("9d9d86f2-a618-42a3-a86a-f21c0d409fcb"),
				Url:             "https://github.com/lariv-in/lariv/plugins/filesystem",
			},
			{
				Name:            "lariv.codemirror",
				Version:         "v0.0.1",
				CompilerVersion: runtime.Version(),
				Fingerprint:     uuid.MustParse("d6047760-0819-4294-b095-78bca2edfd61"),
				Url:             "https://github.com/lariv-in/lariv/plugins/lariv_codemirror",
			},
			{
				Name:            "lariv.formula",
				Version:         "v0.0.1",
				CompilerVersion: runtime.Version(),
				Fingerprint:     uuid.MustParse("77541b17-aa69-46ac-9b37-58c00ad6857b"),
				Url:             "https://github.com/lariv-in/lariv/plugins/lariv_formula",
			},
			{
				Name:            "lariv.finance_common",
				Version:         "v0.0.1",
				CompilerVersion: runtime.Version(),
				Fingerprint:     uuid.MustParse("ee01dd85-c7c4-4c79-b5a7-f9ad95c15ad9"),
				Url:             "https://github.com/lariv-in/lariv/plugins/finance_common",
			},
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
					dashboardlib.ProvideAppsPhaseMeta,
					dashboardlib.RegisterPhaseMeta,
					filesystemlib.ProvideFilesystemPhaseMeta,
					filesystemlib.RegisterPhaseMeta,
					larivcodemirrorlib.ProvideCodemirrorPhaseMeta,
					larivcodemirrorlib.RegisterCodemirrorPhaseMeta,
				},
			},
		},
	}
}
