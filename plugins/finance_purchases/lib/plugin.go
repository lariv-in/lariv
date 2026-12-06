package lib

import (
	"runtime"

	"github.com/google/uuid"
	"github.com/lariv-in/lariv/core"
	bankaccountslib "github.com/lariv-in/lariv/plugins/bank_accounts/lib"
	companieslib "github.com/lariv-in/lariv/plugins/companies/lib"
	contactslib "github.com/lariv-in/lariv/plugins/contacts/lib"
	dashboardlib "github.com/lariv-in/lariv/plugins/dashboard/lib"
	filesystemlib "github.com/lariv-in/lariv/plugins/filesystem/lib"
	financeaccountslib "github.com/lariv-in/lariv/plugins/finance_accounts/lib"
	financeproductslib "github.com/lariv-in/lariv/plugins/finance_products/lib"
	financetaxeslib "github.com/lariv-in/lariv/plugins/finance_taxes/lib"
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
		Name:        "lariv.finance_purchases.provide",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("2f5e6995-804c-4949-8201-06104cf1f40a"),
		Url:         "https://github.com/lariv-in/lariv/plugins/finance_purchases",
	}
	RegisterPhaseMeta = core.PhaseMeta{
		Name:        "lariv.finance_purchases.register",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("b4de9896-7544-4608-a8b0-83896ef3d761"),
		Url:         "https://github.com/lariv-in/lariv/plugins/finance_purchases",
	}
)

func GetPlugin() core.Plugin {
	return core.Plugin{
		Name:            "lariv.finance_purchases",
		Version:         "v0.0.1",
		CompilerVersion: runtime.Version(),
		Fingerprint:     uuid.MustParse("695a64db-1c3e-4a7d-8e02-ead58e788af0"),
		Url:             "https://github.com/lariv-in/lariv/plugins/finance_purchases",
		Dependencies: []core.PluginMeta{
			{
				Name:            "lariv.html_template",
				Version:         "v0.0.1",
				CompilerVersion: runtime.Version(),
				Fingerprint:     uuid.MustParse("69594f49-91ea-45f2-8a28-a11051d81810"),
				Url:             "https://github.com/lariv-in/lariv/plugins/html_template",
			},
			{Name: "lariv.pgdb", Version: "v0.0.1", CompilerVersion: runtime.Version(), Fingerprint: uuid.MustParse("cd31135f-df64-4153-bdba-e6b7046de967"), Url: "https://github.com/lariv-in/lariv/plugins/pgdb"},
			{Name: "lariv.migration", Version: "v0.0.1", CompilerVersion: runtime.Version(), Fingerprint: uuid.MustParse("4cbeb23e-f98f-4e8c-9452-d5fdb8062881"), Url: "https://github.com/lariv-in/lariv/plugins/migration"},
			{Name: "lariv.http_server", Version: "v0.0.1", CompilerVersion: runtime.Version(), Fingerprint: uuid.MustParse("13d02b15-5b90-45f4-9530-8531cd408486"), Url: "https://github.com/lariv-in/lariv/plugins/http_server"},
			{Name: "lariv.web_components", Version: "v0.0.1", CompilerVersion: runtime.Version(), Fingerprint: uuid.MustParse("d9e07f18-cbd7-4018-88a7-45b66b7ff49c"), Url: "https://github.com/lariv-in/lariv/plugins/web_components"},
			{Name: "lariv.users", Version: "v0.0.1", CompilerVersion: runtime.Version(), Fingerprint: uuid.MustParse("7edd2810-b778-4441-84b1-d25c3b25ea47"), Url: "https://github.com/lariv-in/lariv/plugins/users"},
			{Name: "lariv.dashboard", Version: "v0.0.1", CompilerVersion: runtime.Version(), Fingerprint: uuid.MustParse("cd33d91e-9170-4796-9cd0-7f71a9b6dd3e"), Url: "https://github.com/lariv-in/lariv/plugins/dashboard"},
			{Name: "lariv.codemirror", Version: "v0.0.1", CompilerVersion: runtime.Version(), Fingerprint: uuid.MustParse("d6047760-0819-4294-b095-78bca2edfd61"), Url: "https://github.com/lariv-in/lariv/plugins/lariv_codemirror"},
			{Name: "lariv.companies", Version: "v0.0.1", CompilerVersion: runtime.Version(), Fingerprint: uuid.MustParse("332f61c9-30eb-4840-919e-6ed77db50542"), Url: "https://github.com/lariv-in/lariv/plugins/companies"},
			{Name: "lariv.contacts", Version: "v0.0.1", CompilerVersion: runtime.Version(), Fingerprint: uuid.MustParse("d5be0c53-600e-45c9-9299-646209a8d13e"), Url: "https://github.com/lariv-in/lariv/plugins/contacts"},
			{Name: "lariv.transacting_party", Version: "v0.0.1", CompilerVersion: runtime.Version(), Fingerprint: uuid.MustParse("7c277483-50aa-40cd-86ec-12a56c829a91"), Url: "https://github.com/lariv-in/lariv/plugins/transacting_party"},
			{Name: "lariv.bank_accounts", Version: "v0.0.1", CompilerVersion: runtime.Version(), Fingerprint: uuid.MustParse("59165b39-004a-446d-a5f0-9da3f956fdcb"), Url: "https://github.com/lariv-in/lariv/plugins/bank_accounts"},
			{Name: "lariv.filesystem", Version: "v0.0.1", CompilerVersion: runtime.Version(), Fingerprint: uuid.MustParse("9d9d86f2-a618-42a3-a86a-f21c0d409fcb"), Url: "https://github.com/lariv-in/lariv/plugins/filesystem"},
			{Name: "lariv.formula", Version: "v0.0.1", CompilerVersion: runtime.Version(), Fingerprint: uuid.MustParse("77541b17-aa69-46ac-9b37-58c00ad6857b"), Url: "https://github.com/lariv-in/lariv/plugins/lariv_formula"},
			{Name: "lariv.typst", Version: "v0.0.1", CompilerVersion: runtime.Version(), Fingerprint: uuid.MustParse("577a6b92-f242-4cc7-a70f-76b7a5a428bf"), Url: "https://github.com/lariv-in/lariv/plugins/lariv_typst"},
			{Name: "lariv.finance_common", Version: "v0.0.1", CompilerVersion: runtime.Version(), Fingerprint: uuid.MustParse("ee01dd85-c7c4-4c79-b5a7-f9ad95c15ad9"), Url: "https://github.com/lariv-in/lariv/plugins/finance_common"},
			{Name: "lariv.finance_accounts", Version: "v0.0.1", CompilerVersion: runtime.Version(), Fingerprint: uuid.MustParse("aead75db-d96a-4b23-aa6b-258a52e758b9"), Url: "https://github.com/lariv-in/lariv/plugins/finance_accounts"},
			{Name: "lariv.finance_taxes", Version: "v0.0.1", CompilerVersion: runtime.Version(), Fingerprint: uuid.MustParse("9559bb24-fe18-4ee4-a0a2-2c912eb1f31a"), Url: "https://github.com/lariv-in/lariv/plugins/finance_taxes"},
			{Name: "lariv.finance_products", Version: "v0.0.1", CompilerVersion: runtime.Version(), Fingerprint: uuid.MustParse("32987a82-435d-4899-8d88-5c2e41fe37a4"), Url: "https://github.com/lariv-in/lariv/plugins/finance_products"},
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
					companieslib.ProvideCompaniesPhaseMeta,
					companieslib.RegisterPhaseMeta,
					contactslib.RegisterPhaseMeta,
					transactingpartylib.RegisterPhaseMeta,
					bankaccountslib.RegisterPhaseMeta,
					filesystemlib.ProvideFilesystemPhaseMeta,
					filesystemlib.RegisterPhaseMeta,
					larivtypstlib.RegisterTypstRoutePhaseMeta,
					larivtypstlib.RegisterTypstComponentPhaseMeta,
					financeaccountslib.ProvidePhaseMeta,
					financeaccountslib.RegisterPhaseMeta,
					financetaxeslib.RegisterPhaseMeta,
					financeproductslib.RegisterPhaseMeta,
				},
			},
		},
	}
}
