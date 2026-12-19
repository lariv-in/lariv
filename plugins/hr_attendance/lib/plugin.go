// Package lib implements the lariv.hr_attendance plugin for recording employee
// punch-in/punch-out attendance entries (with optional PostGIS coordinates),
// managing attendance records via guarded HTTP routes and HTML fragments, and
// running a background auto-timeout worker that closes expired open punches.
//
// Consumed bus keys:
//
//	db.pg                              *pgxpool.Pool, set by lariv.pgdb.
//	routes                             route registry, set by lariv.http_server.
//	html_frags                         fragment registry, set by lariv.http_server.
//	web_components                     component registry, set by lariv.web_components.
//	dashboard.apps                     launchpad tile collection.
//	users.guards.auth                  RequireAuth middleware.
//	users.current_user                 effective user ID for punch-in/punch-out.
//	users.allowlists                   fail-closed allowlists for AllowView/AllowMutate.
//	hr.services.punch_in               punch-in service invoked by POST /punch-in.
//	hr.services.punch_out              punch-out service invoked by POST /punch-out.
//	hr.services.get_preferences        global shift_duration lookup (optional fallback).
//	hr_holidays.services.effective_schedule  optional per-user auto-timeout lookup.
//
// Published bus keys:
//
//	html_frags                         "lariv.hr_attendance.document", "lariv.hr_attendance.nav", "lariv.hr_attendance.body".
//	web_components                     "lariv-attendance-punch".
//	routes                             11 route specs (22 handlers including /partials and /nav).
//	hr.sidebar_items.attendance        Attendance sidebar item (order 40).
//	dashboard.apps.p_hr_attendance     Attendance launchpad addon tile.
package lib

import (
	"github.com/google/uuid"
	"github.com/lariv-in/lariv/core"
	dashboardlib "github.com/lariv-in/lariv/plugins/dashboard/lib"
	hrlib "github.com/lariv-in/lariv/plugins/hr/lib"
	httpserverlib "github.com/lariv-in/lariv/plugins/http_server/lib"
	locationlib "github.com/lariv-in/lariv/plugins/location/lib"
	migrationlib "github.com/lariv-in/lariv/plugins/migration/lib"
	pgdblib "github.com/lariv-in/lariv/plugins/pgdb/lib"
	userslib "github.com/lariv-in/lariv/plugins/users/lib"
	webcomponentslib "github.com/lariv-in/lariv/plugins/web_components/lib"
)

var (
	// RegisterPhaseMeta identifies the Register phase that installs components, fragments, routes, allowlists, navigation entries, and the auto-timeout worker.
	RegisterPhaseMeta = core.PhaseMeta{
		Name:        "lariv.hr_attendance.register",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("06c882c2-1d06-49c3-851a-cba84ead4802"),
		Url:         "https://github.com/lariv-in/lariv/plugins/hr_attendance",
	}
)

// GetPlugin returns the plugin descriptor for lariv.hr_attendance, including its
// declared dependencies and Register lifecycle phase.
func GetPlugin() core.Plugin {
	return core.Plugin{
		Name:        "lariv.hr_attendance",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("78a8bf88-c55b-433d-9be0-a1357b04fe29"),
		Url:         "https://github.com/lariv-in/lariv/plugins/hr_attendance",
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
			{Name: "lariv.location", Version: "v0.0.1", Fingerprint: uuid.MustParse("fb7ab302-afcf-43ad-90a0-5cda1c5bc8f3"), Url: "https://github.com/lariv-in/lariv/plugins/location"},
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
					locationlib.ProvidePhaseMeta,
					locationlib.RegisterPhaseMeta,
				},
			},
		},
	}
}
