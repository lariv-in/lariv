package lib

import (
	"runtime"

	"github.com/google/uuid"
	"github.com/lariv-in/lariv/core"
	companieslib "github.com/lariv-in/lariv/plugins/companies/lib"
	contactslib "github.com/lariv-in/lariv/plugins/contacts/lib"
	dashboardlib "github.com/lariv-in/lariv/plugins/dashboard/lib"
	httpserverlib "github.com/lariv-in/lariv/plugins/http_server/lib"
	larivcodemirrorlib "github.com/lariv-in/lariv/plugins/lariv_codemirror/lib"
	migrationlib "github.com/lariv-in/lariv/plugins/migration/lib"
	pgdblib "github.com/lariv-in/lariv/plugins/pgdb/lib"
	transactingpartylib "github.com/lariv-in/lariv/plugins/transacting_party/lib"
	userslib "github.com/lariv-in/lariv/plugins/users/lib"
	webcomponentslib "github.com/lariv-in/lariv/plugins/web_components/lib"
)

var (
	RegisterPhaseMeta = core.PhaseMeta{
		Name:        "lariv.crm.register",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("454ea3a9-c09d-4f61-8894-137c93fccbf7"),
		Url:         "https://github.com/lariv-in/lariv/plugins/crm",
	}
)

func GetPlugin() core.Plugin {
	return core.Plugin{
		Name:            "lariv.crm",
		Version:         "v0.0.1",
		CompilerVersion: runtime.Version(),
		Fingerprint:     uuid.MustParse("55507b4a-b9a6-4f14-a091-a3b994408113"),
		Url:             "https://github.com/lariv-in/lariv/plugins/crm",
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
			{
				Name:            "lariv.companies",
				Version:         "v0.0.1",
				CompilerVersion: runtime.Version(),
				Fingerprint:     uuid.MustParse("332f61c9-30eb-4840-919e-6ed77db50542"),
				Url:             "https://github.com/lariv-in/lariv/plugins/companies",
			},
			{
				Name:            "lariv.contacts",
				Version:         "v0.0.1",
				CompilerVersion: runtime.Version(),
				Fingerprint:     uuid.MustParse("d5be0c53-600e-45c9-9299-646209a8d13e"),
				Url:             "https://github.com/lariv-in/lariv/plugins/contacts",
			},
			{
				Name:            "lariv.transacting_party",
				Version:         "v0.0.1",
				CompilerVersion: runtime.Version(),
				Fingerprint:     uuid.MustParse("7c277483-50aa-40cd-86ec-12a56c829a91"),
				Url:             "https://github.com/lariv-in/lariv/plugins/transacting_party",
			},
		},
		Register: []core.Phase{
			{
				PhaseInterface: RegisterPhase{},
				PhaseMeta:      RegisterPhaseMeta,
				Dependencies: []core.PhaseMeta{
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
					companieslib.ProvideCompaniesPhaseMeta,
					companieslib.RegisterPhaseMeta,
					contactslib.RegisterPhaseMeta,
					transactingpartylib.RegisterPhaseMeta,
				},
			},
		},
	}
}
