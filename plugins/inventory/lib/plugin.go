package lib

import (
	"runtime"

	"github.com/google/uuid"
	"github.com/lariv-in/lariv/core"
	companieslib "github.com/lariv-in/lariv/plugins/companies/lib"
	configlib "github.com/lariv-in/lariv/plugins/config/lib"
	contactslib "github.com/lariv-in/lariv/plugins/contacts/lib"
	dashboardlib "github.com/lariv-in/lariv/plugins/dashboard/lib"
	filesystemlib "github.com/lariv-in/lariv/plugins/filesystem/lib"
	httpserverlib "github.com/lariv-in/lariv/plugins/http_server/lib"
	larivcodemirrorlib "github.com/lariv-in/lariv/plugins/lariv_codemirror/lib"
	larivtypstlib "github.com/lariv-in/lariv/plugins/lariv_typst/lib"
	migrationlib "github.com/lariv-in/lariv/plugins/migration/lib"
	pgdblib "github.com/lariv-in/lariv/plugins/pgdb/lib"
	transactingpartylib "github.com/lariv-in/lariv/plugins/transacting_party/lib"
	userslib "github.com/lariv-in/lariv/plugins/users/lib"
	webcomponentslib "github.com/lariv-in/lariv/plugins/web_components/lib"
)

var (
	ProvidePhaseMeta = core.PhaseMeta{
		Name:        "lariv.inventory.provide",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("865dd5e9-74d8-492b-90ea-b259955b8e7a"),
		Url:         "https://github.com/lariv-in/lariv/plugins/inventory",
	}
	RegisterPhaseMeta = core.PhaseMeta{
		Name:        "lariv.inventory.register",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("b445df56-7870-4325-9541-92f9d964bbca"),
		Url:         "https://github.com/lariv-in/lariv/plugins/inventory",
	}
)

func GetPlugin() core.Plugin {
	return core.Plugin{
		Name:            "lariv.inventory",
		Version:         "v0.0.1",
		CompilerVersion: runtime.Version(),
		Fingerprint:     uuid.MustParse("0c29c0e8-890a-4980-9c0c-4aeb4567165e"),
		Url:             "https://github.com/lariv-in/lariv/plugins/inventory",
		Dependencies: []core.PluginMeta{
			{
				Name:            "lariv.html_template",
				Version:         "v0.0.1",
				CompilerVersion: runtime.Version(),
				Fingerprint:     uuid.MustParse("69594f49-91ea-45f2-8a28-a11051d81810"),
				Url:             "https://github.com/lariv-in/lariv/plugins/html_template",
			},
			{
				Name:            "lariv.config",
				Version:         "v0.0.1",
				CompilerVersion: runtime.Version(),
				Fingerprint:     uuid.MustParse("8f8349e5-1d0e-4265-86b9-1ae4db49919d"),
				Url:             "https://github.com/lariv-in/lariv/plugins/config",
			},
			{Name: "lariv.pgdb", Version: "v0.0.1", CompilerVersion: runtime.Version(), Fingerprint: uuid.MustParse("cd31135f-df64-4153-bdba-e6b7046de967"), Url: "https://github.com/lariv-in/lariv/plugins/pgdb"},
			{Name: "lariv.migration", Version: "v0.0.1", CompilerVersion: runtime.Version(), Fingerprint: uuid.MustParse("4cbeb23e-f98f-4e8c-9452-d5fdb8062881"), Url: "https://github.com/lariv-in/lariv/plugins/migration"},
			{Name: "lariv.http_server", Version: "v0.0.1", CompilerVersion: runtime.Version(), Fingerprint: uuid.MustParse("13d02b15-5b90-45f4-9530-8531cd408486"), Url: "https://github.com/lariv-in/lariv/plugins/http_server"},
			{Name: "lariv.web_components", Version: "v0.0.1", CompilerVersion: runtime.Version(), Fingerprint: uuid.MustParse("d9e07f18-cbd7-4018-88a7-45b66b7ff49c"), Url: "https://github.com/lariv-in/lariv/plugins/web_components"},
			{Name: "lariv.users", Version: "v0.0.1", CompilerVersion: runtime.Version(), Fingerprint: uuid.MustParse("7edd2810-b778-4441-84b1-d25c3b25ea47"), Url: "https://github.com/lariv-in/lariv/plugins/users"},
			{Name: "lariv.dashboard", Version: "v0.0.1", CompilerVersion: runtime.Version(), Fingerprint: uuid.MustParse("cd33d91e-9170-4796-9cd0-7f71a9b6dd3e"), Url: "https://github.com/lariv-in/lariv/plugins/dashboard"},
			{Name: "lariv.codemirror", Version: "v0.0.1", CompilerVersion: runtime.Version(), Fingerprint: uuid.MustParse("d6047760-0819-4294-b095-78bca2edfd61"), Url: "https://github.com/lariv-in/lariv/plugins/lariv_codemirror"},
			{Name: "lariv.formula", Version: "v0.0.1", CompilerVersion: runtime.Version(), Fingerprint: uuid.MustParse("77541b17-aa69-46ac-9b37-58c00ad6857b"), Url: "https://github.com/lariv-in/lariv/plugins/lariv_formula"},
			{Name: "lariv.typst", Version: "v0.0.1", CompilerVersion: runtime.Version(), Fingerprint: uuid.MustParse("577a6b92-f242-4cc7-a70f-76b7a5a428bf"), Url: "https://github.com/lariv-in/lariv/plugins/lariv_typst"},
			{Name: "lariv.companies", Version: "v0.0.1", CompilerVersion: runtime.Version(), Fingerprint: uuid.MustParse("332f61c9-30eb-4840-919e-6ed77db50542"), Url: "https://github.com/lariv-in/lariv/plugins/companies"},
			{Name: "lariv.contacts", Version: "v0.0.1", CompilerVersion: runtime.Version(), Fingerprint: uuid.MustParse("d5be0c53-600e-45c9-9299-646209a8d13e"), Url: "https://github.com/lariv-in/lariv/plugins/contacts"},
			{Name: "lariv.transacting_party", Version: "v0.0.1", CompilerVersion: runtime.Version(), Fingerprint: uuid.MustParse("7c277483-50aa-40cd-86ec-12a56c829a91"), Url: "https://github.com/lariv-in/lariv/plugins/transacting_party"},
			{Name: "lariv.filesystem", Version: "v0.0.1", CompilerVersion: runtime.Version(), Fingerprint: uuid.MustParse("9d9d86f2-a618-42a3-a86a-f21c0d409fcb"), Url: "https://github.com/lariv-in/lariv/plugins/filesystem"},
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
					configlib.ProvideConfigPhaseMeta,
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
					larivtypstlib.RegisterTypstRoutePhaseMeta,
					larivtypstlib.RegisterTypstComponentPhaseMeta,
					companieslib.ProvideCompaniesPhaseMeta,
					companieslib.RegisterPhaseMeta,
					contactslib.RegisterPhaseMeta,
					transactingpartylib.RegisterPhaseMeta,
					filesystemlib.ProvideFilesystemPhaseMeta,
					filesystemlib.RegisterPhaseMeta,
				},
			},
		},
	}
}
