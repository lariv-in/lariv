package lib

import (
	"runtime"

	"github.com/google/uuid"
	"github.com/lariv-in/lariv/core"
	dashboardlib "github.com/lariv-in/lariv/plugins/dashboard/lib"
	httpserverlib "github.com/lariv-in/lariv/plugins/http_server/lib"
	larivcodemirrorlib "github.com/lariv-in/lariv/plugins/lariv_codemirror/lib"
	migrationlib "github.com/lariv-in/lariv/plugins/migration/lib"
	pgdblib "github.com/lariv-in/lariv/plugins/pgdb/lib"
	userslib "github.com/lariv-in/lariv/plugins/users/lib"
	webcomponentslib "github.com/lariv-in/lariv/plugins/web_components/lib"
)

var (
	ProvidePhaseMeta = core.PhaseMeta{
		Name:        "lariv.todo.provide",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("b6b8f481-0c68-406c-bce3-3fa748abbe02"),
		Url:         "https://github.com/lariv-in/lariv/plugins/todo",
	}
	RegisterPhaseMeta = core.PhaseMeta{
		Name:        "lariv.todo.register",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("9fa4aa20-799b-4e4b-a6cd-df05df7da9cc"),
		Url:         "https://github.com/lariv-in/lariv/plugins/todo",
	}
)

func GetPlugin() core.Plugin {
	return core.Plugin{
		Name:            "lariv.todo",
		Version:         "v0.0.1",
		CompilerVersion: runtime.Version(),
		Fingerprint:     uuid.MustParse("35f59359-9825-43fe-b383-95df9c73f9cd"),
		Url:             "https://github.com/lariv-in/lariv/plugins/todo",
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
				Name:            "lariv.codemirror",
				Version:         "v0.0.1",
				CompilerVersion: runtime.Version(),
				Fingerprint:     uuid.MustParse("d6047760-0819-4294-b095-78bca2edfd61"),
				Url:             "https://github.com/lariv-in/lariv/plugins/lariv_codemirror",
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
					larivcodemirrorlib.ProvideCodemirrorPhaseMeta,
					larivcodemirrorlib.RegisterCodemirrorPhaseMeta,
				},
			},
		},
	}
}
