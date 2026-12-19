package lib

import (
	"runtime"

	"github.com/google/uuid"
	"github.com/lariv-in/lariv/core"
	documentslib "github.com/lariv-in/lariv/plugins/documents/lib"
	financeaccountslib "github.com/lariv-in/lariv/plugins/finance_accounts/lib"
	httpserverlib "github.com/lariv-in/lariv/plugins/http_server/lib"
	migrationlib "github.com/lariv-in/lariv/plugins/migration/lib"
	pgdblib "github.com/lariv-in/lariv/plugins/pgdb/lib"
	userslib "github.com/lariv-in/lariv/plugins/users/lib"
	webcomponentslib "github.com/lariv-in/lariv/plugins/web_components/lib"
)

var (
	RegisterPhaseMeta = core.PhaseMeta{
		Name:        "lariv.finance_transaction_documents.register",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("4f8a2c31-9e14-4d6b-8a0f-3c5d7e9b1a24"),
		Url:         "https://github.com/lariv-in/lariv/plugins/finance_transaction_documents",
	}
)

func GetPlugin() core.Plugin {
	return core.Plugin{
		Name:            "lariv.finance_transaction_documents",
		Version:         "v0.0.1",
		CompilerVersion: runtime.Version(),
		Fingerprint:     uuid.MustParse("9b2d4e61-7c38-4f1a-b5e2-8d4c6f0a3e19"),
		Url:             "https://github.com/lariv-in/lariv/plugins/finance_transaction_documents",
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
				Name:            "lariv.documents",
				Version:         "v0.0.1",
				CompilerVersion: runtime.Version(),
				Fingerprint:     uuid.MustParse("ab608158-26ad-4680-9dbb-5bccc047e373"),
				Url:             "https://github.com/lariv-in/lariv/plugins/documents",
			},
			{
				Name:            "lariv.finance_accounts",
				Version:         "v0.0.1",
				CompilerVersion: runtime.Version(),
				Fingerprint:     uuid.MustParse("aead75db-d96a-4b23-aa6b-258a52e758b9"),
				Url:             "https://github.com/lariv-in/lariv/plugins/finance_accounts",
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
					documentslib.ProvidePhaseMeta,
					documentslib.RegisterPhaseMeta,
					financeaccountslib.ProvidePhaseMeta,
					financeaccountslib.RegisterPhaseMeta,
				},
			},
		},
	}
}
