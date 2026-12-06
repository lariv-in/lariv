package lib

import (
	"runtime"

	"github.com/google/uuid"
	"github.com/lariv-in/lariv/core"
	companieslib "github.com/lariv-in/lariv/plugins/companies/lib"
	contactslib "github.com/lariv-in/lariv/plugins/contacts/lib"
	financeaccountslib "github.com/lariv-in/lariv/plugins/finance_accounts/lib"
	httpserverlib "github.com/lariv-in/lariv/plugins/http_server/lib"
	larivcodemirrorlib "github.com/lariv-in/lariv/plugins/lariv_codemirror/lib"
	pgdblib "github.com/lariv-in/lariv/plugins/pgdb/lib"
	transactingpartylib "github.com/lariv-in/lariv/plugins/transacting_party/lib"
	userslib "github.com/lariv-in/lariv/plugins/users/lib"
	webcomponentslib "github.com/lariv-in/lariv/plugins/web_components/lib"
)

var (
	ProvidePhaseMeta = core.PhaseMeta{
		Name:        "lariv.finance_transacting_parties.provide",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("d35cb7ed-642b-4724-8999-5a8deb993a32"),
		Url:         "https://github.com/lariv-in/lariv/plugins/finance_transacting_parties",
	}
	RegisterPhaseMeta = core.PhaseMeta{
		Name:        "lariv.finance_transacting_parties.register",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("5ff35527-38bd-4ece-9157-2cde4cf4f878"),
		Url:         "https://github.com/lariv-in/lariv/plugins/finance_transacting_parties",
	}
)

func GetPlugin() core.Plugin {
	return core.Plugin{
		Name:            "lariv.finance_transacting_parties",
		Version:         "v0.0.1",
		CompilerVersion: runtime.Version(),
		Fingerprint:     uuid.MustParse("b7a3ca88-cca3-4d66-8d8d-40dc156e8d82"),
		Url:             "https://github.com/lariv-in/lariv/plugins/finance_transacting_parties",
		Dependencies: []core.PluginMeta{
			{
				Name:            "lariv.html_template",
				Version:         "v0.0.1",
				CompilerVersion: runtime.Version(),
				Fingerprint:     uuid.MustParse("69594f49-91ea-45f2-8a28-a11051d81810"),
				Url:             "https://github.com/lariv-in/lariv/plugins/html_template",
			},
			{Name: "lariv.pgdb", Version: "v0.0.1", CompilerVersion: runtime.Version(), Fingerprint: uuid.MustParse("cd31135f-df64-4153-bdba-e6b7046de967"), Url: "https://github.com/lariv-in/lariv/plugins/pgdb"},
			{Name: "lariv.http_server", Version: "v0.0.1", CompilerVersion: runtime.Version(), Fingerprint: uuid.MustParse("13d02b15-5b90-45f4-9530-8531cd408486"), Url: "https://github.com/lariv-in/lariv/plugins/http_server"},
			{Name: "lariv.web_components", Version: "v0.0.1", CompilerVersion: runtime.Version(), Fingerprint: uuid.MustParse("d9e07f18-cbd7-4018-88a7-45b66b7ff49c"), Url: "https://github.com/lariv-in/lariv/plugins/web_components"},
			{Name: "lariv.users", Version: "v0.0.1", CompilerVersion: runtime.Version(), Fingerprint: uuid.MustParse("7edd2810-b778-4441-84b1-d25c3b25ea47"), Url: "https://github.com/lariv-in/lariv/plugins/users"},
			{Name: "lariv.codemirror", Version: "v0.0.1", CompilerVersion: runtime.Version(), Fingerprint: uuid.MustParse("d6047760-0819-4294-b095-78bca2edfd61"), Url: "https://github.com/lariv-in/lariv/plugins/lariv_codemirror"},
			{Name: "lariv.companies", Version: "v0.0.1", CompilerVersion: runtime.Version(), Fingerprint: uuid.MustParse("332f61c9-30eb-4840-919e-6ed77db50542"), Url: "https://github.com/lariv-in/lariv/plugins/companies"},
			{Name: "lariv.contacts", Version: "v0.0.1", CompilerVersion: runtime.Version(), Fingerprint: uuid.MustParse("d5be0c53-600e-45c9-9299-646209a8d13e"), Url: "https://github.com/lariv-in/lariv/plugins/contacts"},
			{Name: "lariv.transacting_party", Version: "v0.0.1", CompilerVersion: runtime.Version(), Fingerprint: uuid.MustParse("7c277483-50aa-40cd-86ec-12a56c829a91"), Url: "https://github.com/lariv-in/lariv/plugins/transacting_party"},
			{Name: "lariv.formula", Version: "v0.0.1", CompilerVersion: runtime.Version(), Fingerprint: uuid.MustParse("77541b17-aa69-46ac-9b37-58c00ad6857b"), Url: "https://github.com/lariv-in/lariv/plugins/lariv_formula"},
			{Name: "lariv.finance_common", Version: "v0.0.1", CompilerVersion: runtime.Version(), Fingerprint: uuid.MustParse("ee01dd85-c7c4-4c79-b5a7-f9ad95c15ad9"), Url: "https://github.com/lariv-in/lariv/plugins/finance_common"},
			{Name: "lariv.finance_accounts", Version: "v0.0.1", CompilerVersion: runtime.Version(), Fingerprint: uuid.MustParse("aead75db-d96a-4b23-aa6b-258a52e758b9"), Url: "https://github.com/lariv-in/lariv/plugins/finance_accounts"},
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
					httpserverlib.ProvideRoutesPhaseMeta,
					httpserverlib.ProvideHTMLFragsPhaseMeta,
					webcomponentslib.ProvideWebComponentsPhaseMeta,
					webcomponentslib.RegisterWebComponentsRoutePhaseMeta,
					userslib.RegisterPhaseMeta,
					larivcodemirrorlib.ProvideCodemirrorPhaseMeta,
					larivcodemirrorlib.RegisterCodemirrorPhaseMeta,
					companieslib.ProvideCompaniesPhaseMeta,
					companieslib.RegisterPhaseMeta,
					contactslib.RegisterPhaseMeta,
					transactingpartylib.RegisterPhaseMeta,
					financeaccountslib.ProvidePhaseMeta,
					financeaccountslib.RegisterPhaseMeta,
				},
			},
		},
	}
}
