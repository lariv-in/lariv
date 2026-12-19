// Package lib implements the lariv.hr_holidays plugin for managing public/optional
// holidays, working-day overrides, global and per-user off-day/off-hour blocks,
// work schedules, Indian public holiday ICS import, and schedule resolution
// services consumed by sibling HR plugins.
//
// Consumed bus keys:
//
//	db.pg                      *pgxpool.Pool, set by lariv.pgdb.
//	migrations                 *migration.Registry, set by lariv.migration.
//	routes                     route registry, set by lariv.http_server.
//	html_frags                 fragment registry, set by lariv.http_server.
//	dashboard.apps             launchpad tile collection.
//	users.guards.auth          RequireAuth middleware.
//	users.allowlists           fail-closed allowlists for AllowView/AllowMutate/AllowImport.
//
// Published bus keys:
//
//	migrations["hr_holidays"]              schema migration v1 (create_hr_holidays_calendar).
//	hr_holidays.services.resolve_day       ResolveDayFunc.
//	hr_holidays.services.resolve_range     ResolveRangeFunc.
//	hr_holidays.services.effective_schedule EffectiveScheduleFunc.
//	html_frags                             "lariv.hr_holidays.document", "lariv.hr_holidays.nav", "lariv.hr_holidays.body".
//	routes                                 29 route specs (64 handlers including /partials and /nav).
//	hr.sidebar_items.{holidays,off_blocks,work_schedules}  sidebar entries (orders 30-32).
//	dashboard.apps.p_hr_holidays           "Calendar & Off Days" launchpad addon tile.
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
	// RegisterPhaseMeta identifies the Register phase that installs migrations, services, fragments, routes, allowlists, and navigation entries.
	RegisterPhaseMeta = core.PhaseMeta{
		Name:        "lariv.hr_holidays.register",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("53372b01-e8a0-4675-8ca2-565a300e2089"),
		Url:         "https://github.com/lariv-in/lariv/plugins/hr_holidays",
	}
)

// GetPlugin returns the plugin descriptor for lariv.hr_holidays, including its
// declared dependencies and Register lifecycle phase.
func GetPlugin() core.Plugin {
	return core.Plugin{
		Name:        "lariv.hr_holidays",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("d1700691-b58f-4c52-b1ac-0246219b02d1"),
		Url:         "https://github.com/lariv-in/lariv/plugins/hr_holidays",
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
