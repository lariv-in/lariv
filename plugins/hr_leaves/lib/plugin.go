// Package lib implements the lariv.hr_leaves plugin: hardcoded leave types,
// leave applications and approval workflow, leave journal balances and
// accruals, PostgreSQL migrations, guarded HTTP routes, HTML fragments, and
// bus services consumed by sibling HR plugins.
package lib

import (
	"github.com/google/uuid"
	"github.com/lariv-in/lariv/core"
	dashboardlib "github.com/lariv-in/lariv/plugins/dashboard/lib"
	hrlib "github.com/lariv-in/lariv/plugins/hr/lib"
	httpserverlib "github.com/lariv-in/lariv/plugins/http_server/lib"
	migrationlib "github.com/lariv-in/lariv/plugins/migration/lib"
	pgdblib "github.com/lariv-in/lariv/plugins/pgdb/lib"
	userslib "github.com/lariv-in/lariv/plugins/users/lib"
	webcomponentslib "github.com/lariv-in/lariv/plugins/web_components/lib"
)

var (
	// RegisterPhaseMeta identifies the lariv.hr_leaves Register lifecycle phase.
	RegisterPhaseMeta = core.PhaseMeta{
		Name:        "lariv.hr_leaves.register",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("5cfab62a-5624-4328-a6db-6b8d945f2ed7"),
		Url:         "https://github.com/lariv-in/lariv/plugins/hr_leaves",
	}
)

// GetPlugin returns the lariv.hr_leaves plugin descriptor, including its
// plugin dependencies and single Register phase.
func GetPlugin() core.Plugin {
	return core.Plugin{
		Name:        "lariv.hr_leaves",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("550b5ca1-4378-428d-be64-9d3ea47fa47b"),
		Url:         "https://github.com/lariv-in/lariv/plugins/hr_leaves",
		Dependencies: []core.PluginMeta{
			{
				Name:        "lariv.html_template",
				Version:     "v0.0.1",
				Fingerprint: uuid.MustParse("69594f49-91ea-45f2-8a28-a11051d81810"),
				Url:         "https://github.com/lariv-in/lariv/plugins/html_template",
			},
			{Name: "lariv.pgdb", Version: "v0.0.1", Fingerprint: uuid.MustParse("cd31135f-df64-4153-bdba-e6b7046de967"), Url: "https://github.com/lariv-in/lariv/plugins/pgdb"},
			{Name: "lariv.migration", Version: "v0.0.1", Fingerprint: uuid.MustParse("4cbeb23e-f98f-4e8c-9452-d5fdb8062881"), Url: "https://github.com/lariv-in/lariv/plugins/migration"},
			{Name: "lariv.http_server", Version: "v0.0.1", Fingerprint: uuid.MustParse("13d02b15-5b90-45f4-9530-8531cd408486"), Url: "https://github.com/lariv-in/lariv/plugins/http_server"},
			{Name: "lariv.web_components", Version: "v0.0.1", Fingerprint: uuid.MustParse("d9e07f18-cbd7-4018-88a7-45b66b7ff49c"), Url: "https://github.com/lariv-in/lariv/plugins/web_components"},
			{Name: "lariv.users", Version: "v0.0.1", Fingerprint: uuid.MustParse("7edd2810-b778-4441-84b1-d25c3b25ea47"), Url: "https://github.com/lariv-in/lariv/plugins/users"},
			{Name: "lariv.dashboard", Version: "v0.0.1", Fingerprint: uuid.MustParse("cd33d91e-9170-4796-9cd0-7f71a9b6dd3e"), Url: "https://github.com/lariv-in/lariv/plugins/dashboard"},
			{Name: "lariv.hr", Version: "v0.0.1", Fingerprint: uuid.MustParse("d8021f80-2c78-4979-b5a1-716ab84d74f1"), Url: "https://github.com/lariv-in/lariv/plugins/hr"},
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
					hrlib.ProvidePhaseMeta,
					hrlib.RegisterPhaseMeta,
				},
			},
		},
	}
}
