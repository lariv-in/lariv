// Package lib implements the lariv.hr_id_cards plugin for generating single and
// bulk CR80 employee identity cards using Typst templates, PASETO v4.public
// Ed25519 signatures, and client-side Aztec verification codes.
//
// Consumed bus keys:
//
//	db.pg                      *pgxpool.Pool, set by lariv.pgdb.
//	migrations                 *migration.Registry, set by lariv.migration.
//	routes                     route registry, set by lariv.http_server.
//	web_components             component registry, set by lariv.web_components.
//	users.guards.auth          RequireAuth middleware.
//	filesystem.services.open_node  optional blob reader for missing-photo/signature fallback.
//	hr.preferences_addons      HR Preferences section registry.
//	hr.employee_detail_actions employee detail action button registry.
//	hr.employee_bulk_actions   employee list bulk action registry.
//	hr.services.get_employee   employee lookup service.
//
// Published bus keys:
//
//	hr_id_cards.default_card_template  optional Go text/template override string.
//	hr_id_cards.default_card_assets    *map[string]any of filename to []byte assets.
//	migrations["hr_id_cards"]          schema migrations v1-v3.
//	web_components                     "lariv-hr-id-cards-sheet", "lariv-hr-id-card-preview".
//	routes                             6 route specs (17 handlers including /partials and /nav).
package lib

import (
	"github.com/google/uuid"
	"github.com/lariv-in/lariv/core"
	filesystemlib "github.com/lariv-in/lariv/plugins/filesystem/lib"
	hrlib "github.com/lariv-in/lariv/plugins/hr/lib"
	httpserverlib "github.com/lariv-in/lariv/plugins/http_server/lib"
	larivazteclib "github.com/lariv-in/lariv/plugins/lariv_aztec/lib"
	larivcodemirrorlib "github.com/lariv-in/lariv/plugins/lariv_codemirror/lib"
	larivtypstlib "github.com/lariv-in/lariv/plugins/lariv_typst/lib"
	migrationlib "github.com/lariv-in/lariv/plugins/migration/lib"
	pgdblib "github.com/lariv-in/lariv/plugins/pgdb/lib"
	userslib "github.com/lariv-in/lariv/plugins/users/lib"
	webcomponentslib "github.com/lariv-in/lariv/plugins/web_components/lib"
)

var (
	// ProvidePhaseMeta identifies the Provide phase that seeds hr_id_cards bus keys.
	ProvidePhaseMeta = core.PhaseMeta{
		Name:        "lariv.hr_id_cards.provide",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("8f3b2a10-5c4d-4e9f-a1b2-3c4d5e6f7a8b"),
		Url:         "https://github.com/lariv-in/lariv/plugins/hr_id_cards",
	}
	// RegisterPhaseMeta identifies the Register phase that installs migrations, web components, routes, and HR extension hooks.
	RegisterPhaseMeta = core.PhaseMeta{
		Name:        "lariv.hr_id_cards.register",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("46ee1614-0553-4628-9ae0-fbf0d8037179"),
		Url:         "https://github.com/lariv-in/lariv/plugins/hr_id_cards",
	}
)

// GetPlugin returns the plugin descriptor for lariv.hr_id_cards, including its
// declared dependencies and Provide/Register lifecycle phases.
func GetPlugin() core.Plugin {
	return core.Plugin{
		Name:        "lariv.hr_id_cards",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("4c9b2e8e-6f4a-4e2c-9a1e-8c7b6d5e4f3a"),
		Url:         "https://github.com/lariv-in/lariv/plugins/hr_id_cards",
		Dependencies: []core.PluginMeta{
			meta("lariv.html_template", "69594f49-91ea-45f2-8a28-a11051d81810", "https://github.com/lariv-in/lariv/plugins/html_template"),
			meta("lariv.pgdb", "cd31135f-df64-4153-bdba-e6b7046de967", "https://github.com/lariv-in/lariv/plugins/pgdb"),
			meta("lariv.migration", "4cbeb23e-f98f-4e8c-9452-d5fdb8062881", "https://github.com/lariv-in/lariv/plugins/migration"),
			meta("lariv.http_server", "13d02b15-5b90-45f4-9530-8531cd408486", "https://github.com/lariv-in/lariv/plugins/http_server"),
			meta("lariv.web_components", "d9e07f18-cbd7-4018-88a7-45b66b7ff49c", "https://github.com/lariv-in/lariv/plugins/web_components"),
			meta("lariv.users", "7edd2810-b778-4441-84b1-d25c3b25ea47", "https://github.com/lariv-in/lariv/plugins/users"),
			meta("lariv.hr", "d8021f80-2c78-4979-b5a1-716ab84d74f1", "https://github.com/lariv-in/lariv/plugins/hr"),
			meta("lariv.filesystem", "9d9d86f2-a618-42a3-a86a-f21c0d409fcb", "https://github.com/lariv-in/lariv/plugins/filesystem"),
			meta("lariv.codemirror", "d6047760-0819-4294-b095-78bca2edfd61", "https://github.com/lariv-in/lariv/plugins/lariv_codemirror"),
			meta("lariv.typst", "577a6b92-f242-4cc7-a70f-76b7a5a428bf", "https://github.com/lariv-in/lariv/plugins/lariv_typst"),
			meta("lariv.aztec", "a1c4e829-6d13-4f92-b571-2e9a4c6d8f01", "https://github.com/lariv-in/lariv/plugins/lariv_aztec"),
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
					hrlib.ProvidePhaseMeta,
					hrlib.RegisterPhaseMeta,
					filesystemlib.ProvideFilesystemPhaseMeta,
					filesystemlib.RegisterPhaseMeta,
					larivcodemirrorlib.ProvideCodemirrorPhaseMeta,
					larivcodemirrorlib.RegisterCodemirrorPhaseMeta,
					larivtypstlib.RegisterTypstRoutePhaseMeta,
					larivtypstlib.RegisterTypstComponentPhaseMeta,
					larivazteclib.RegisterPhaseMeta,
				},
			},
		},
	}
}

func meta(name, fingerprint, url string) core.PluginMeta {
	return core.PluginMeta{
		Name:        name,
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse(fingerprint),
		Url:         url,
	}
}
