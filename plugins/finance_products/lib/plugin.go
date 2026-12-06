package lib

import (
	"runtime"

	"github.com/google/uuid"
	"github.com/lariv-in/lariv/core"
	dashboardlib "github.com/lariv-in/lariv/plugins/dashboard/lib"
	financeaccountslib "github.com/lariv-in/lariv/plugins/finance_accounts/lib"
	financetaxeslib "github.com/lariv-in/lariv/plugins/finance_taxes/lib"
	httpserverlib "github.com/lariv-in/lariv/plugins/http_server/lib"
	larivcodemirrorlib "github.com/lariv-in/lariv/plugins/lariv_codemirror/lib"
	migrationlib "github.com/lariv-in/lariv/plugins/migration/lib"
	pgdblib "github.com/lariv-in/lariv/plugins/pgdb/lib"
	userslib "github.com/lariv-in/lariv/plugins/users/lib"
	webcomponentslib "github.com/lariv-in/lariv/plugins/web_components/lib"
)

var (
	RegisterPhaseMeta = core.PhaseMeta{
		Name:        "lariv.finance_products.register",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("d4bf3937-96d0-4ecd-960e-f0f81a0740c6"),
		Url:         "https://github.com/lariv-in/lariv/plugins/finance_products",
	}
)

func GetPlugin() core.Plugin {
	return core.Plugin{
		Name:            "lariv.finance_products",
		Version:         "v0.0.1",
		CompilerVersion: runtime.Version(),
		Fingerprint:     uuid.MustParse("32987a82-435d-4899-8d88-5c2e41fe37a4"),
		Url:             "https://github.com/lariv-in/lariv/plugins/finance_products",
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
			{Name: "lariv.formula", Version: "v0.0.1", CompilerVersion: runtime.Version(), Fingerprint: uuid.MustParse("77541b17-aa69-46ac-9b37-58c00ad6857b"), Url: "https://github.com/lariv-in/lariv/plugins/lariv_formula"},
			{Name: "lariv.finance_common", Version: "v0.0.1", CompilerVersion: runtime.Version(), Fingerprint: uuid.MustParse("ee01dd85-c7c4-4c79-b5a7-f9ad95c15ad9"), Url: "https://github.com/lariv-in/lariv/plugins/finance_common"},
			{Name: "lariv.finance_accounts", Version: "v0.0.1", CompilerVersion: runtime.Version(), Fingerprint: uuid.MustParse("aead75db-d96a-4b23-aa6b-258a52e758b9"), Url: "https://github.com/lariv-in/lariv/plugins/finance_accounts"},
			{Name: "lariv.finance_taxes", Version: "v0.0.1", CompilerVersion: runtime.Version(), Fingerprint: uuid.MustParse("9559bb24-fe18-4ee4-a0a2-2c912eb1f31a"), Url: "https://github.com/lariv-in/lariv/plugins/finance_taxes"},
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
					financeaccountslib.ProvidePhaseMeta,
					financeaccountslib.RegisterPhaseMeta,
					financetaxeslib.RegisterPhaseMeta,
				},
			},
		},
	}
}
