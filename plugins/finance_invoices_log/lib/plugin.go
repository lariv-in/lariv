// Package lib implements the lariv.finance_invoices_log plugin, adding an
// audit-log sidebar entry, a superuser-only audit-log viewer route per invoice
// lifecycle kind, and a transactional transition hook that copies header audit
// logs across invoice state transitions.
package lib

import (
	"github.com/google/uuid"
	"github.com/lariv-in/lariv/core"
	financeaccountslib "github.com/lariv-in/lariv/plugins/finance_accounts/lib"
	financeinvoiceslib "github.com/lariv-in/lariv/plugins/finance_invoices/lib"
	httpserverlib "github.com/lariv-in/lariv/plugins/http_server/lib"
	logginglib "github.com/lariv-in/lariv/plugins/logging/lib"
	pgdblib "github.com/lariv-in/lariv/plugins/pgdb/lib"
	userslib "github.com/lariv-in/lariv/plugins/users/lib"
	webcomponentslib "github.com/lariv-in/lariv/plugins/web_components/lib"
)

// Phase metadata registered by lariv.finance_invoices_log.
var (
	// RegisterPhaseMeta identifies the Register phase that installs fragments,
	// routes, the invoice detail menu item, and the transition hook.
	RegisterPhaseMeta = core.PhaseMeta{
		Name:        "lariv.finance_invoices_log.register",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("10ed6f60-f16a-477c-a793-eaf5f9cc86de"),
		Url:         "https://github.com/lariv-in/lariv/plugins/finance_invoices_log",
	}
)

// GetPlugin returns the lariv.finance_invoices_log plugin descriptor, its
// dependencies, and its Register phase.
func GetPlugin() core.Plugin {
	return core.Plugin{
		Name:        "lariv.finance_invoices_log",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("7daea665-0338-4ef4-97bd-8e06bd5807c3"),
		Url:         "https://github.com/lariv-in/lariv/plugins/finance_invoices_log",
		Dependencies: []core.PluginMeta{
			{
				Name:        "lariv.html_template",
				Version:     "v0.0.1",
				Fingerprint: uuid.MustParse("69594f49-91ea-45f2-8a28-a11051d81810"),
				Url:         "https://github.com/lariv-in/lariv/plugins/html_template",
			},
			{Name: "lariv.pgdb", Version: "v0.0.1", Fingerprint: uuid.MustParse("cd31135f-df64-4153-bdba-e6b7046de967"), Url: "https://github.com/lariv-in/lariv/plugins/pgdb"},
			{Name: "lariv.http_server", Version: "v0.0.1", Fingerprint: uuid.MustParse("13d02b15-5b90-45f4-9530-8531cd408486"), Url: "https://github.com/lariv-in/lariv/plugins/http_server"},
			{Name: "lariv.web_components", Version: "v0.0.1", Fingerprint: uuid.MustParse("d9e07f18-cbd7-4018-88a7-45b66b7ff49c"), Url: "https://github.com/lariv-in/lariv/plugins/web_components"},
			{Name: "lariv.users", Version: "v0.0.1", Fingerprint: uuid.MustParse("7edd2810-b778-4441-84b1-d25c3b25ea47"), Url: "https://github.com/lariv-in/lariv/plugins/users"},
			{Name: "lariv.logging", Version: "v0.0.1", Fingerprint: uuid.MustParse("3570ffac-3188-4d5e-98db-74b682d46e95"), Url: "https://github.com/lariv-in/lariv/plugins/logging"},
			{Name: "lariv.finance_accounts", Version: "v0.0.1", Fingerprint: uuid.MustParse("aead75db-d96a-4b23-aa6b-258a52e758b9"), Url: "https://github.com/lariv-in/lariv/plugins/finance_accounts"},
			{Name: "lariv.finance_invoices", Version: "v0.0.1", Fingerprint: uuid.MustParse("0c5955d2-1cdc-471b-a94a-8f8c704d72c6"), Url: "https://github.com/lariv-in/lariv/plugins/finance_invoices"},
		},
		Register: []core.Phase{
			{
				PhaseInterface: RegisterPhase{},
				PhaseMeta:      RegisterPhaseMeta,
				Dependencies: []core.PhaseMeta{
					pgdblib.ProvidePgDBPhaseMeta,
					pgdblib.RegisterPgDBConfigPhaseMeta,
					httpserverlib.ProvideRoutesPhaseMeta,
					httpserverlib.ProvideHTMLFragsPhaseMeta,
					webcomponentslib.ProvideWebComponentsPhaseMeta,
					webcomponentslib.RegisterWebComponentsRoutePhaseMeta,
					userslib.RegisterPhaseMeta,
					logginglib.RegisterPhaseMeta,
					financeaccountslib.ProvidePhaseMeta,
					financeaccountslib.RegisterPhaseMeta,
					financeinvoiceslib.ProvidePhaseMeta,
					financeinvoiceslib.RegisterPhaseMeta,
				},
			},
		},
	}
}
