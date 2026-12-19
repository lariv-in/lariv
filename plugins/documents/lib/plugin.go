package lib

import (
	"github.com/google/uuid"
	"github.com/lariv-in/lariv/core"
	dashboardlib "github.com/lariv-in/lariv/plugins/dashboard/lib"
	httpserverlib "github.com/lariv-in/lariv/plugins/http_server/lib"
	larivcodemirrorlib "github.com/lariv-in/lariv/plugins/lariv_codemirror/lib"
	larivmilkdownlib "github.com/lariv-in/lariv/plugins/lariv_milkdown/lib"
	migrationlib "github.com/lariv-in/lariv/plugins/migration/lib"
	pgdblib "github.com/lariv-in/lariv/plugins/pgdb/lib"
	userslib "github.com/lariv-in/lariv/plugins/users/lib"
	webcomponentslib "github.com/lariv-in/lariv/plugins/web_components/lib"
)

var (
	// ProvidePhaseMeta identifies the Provide phase that seeds empty extension hook maps on the bus.
	ProvidePhaseMeta = core.PhaseMeta{
		Name:        "lariv.documents.provide",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("8b2a9b42-d24e-4b64-bf40-8c956a9f8f56"),
		Url:         "https://github.com/lariv-in/lariv/plugins/documents",
	}
	// RegisterPhaseMeta identifies the Register phase that runs Install to register models,
	// services, migrations, web components, HTML fragments, routes, and the dashboard tile.
	RegisterPhaseMeta = core.PhaseMeta{
		Name:        "lariv.documents.register",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("3ff71f1f-cdf7-400d-af2e-26a89a260340"),
		Url:         "https://github.com/lariv-in/lariv/plugins/documents",
	}
)

// GetPlugin returns the lariv.documents plugin definition, declaring its ten
// plugin dependencies, Provide phase, and Register phase.
func GetPlugin() core.Plugin {
	return core.Plugin{
		Name:        "lariv.documents",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("ab608158-26ad-4680-9dbb-5bccc047e373"),
		Url:         "https://github.com/lariv-in/lariv/plugins/documents",
		Dependencies: []core.PluginMeta{
			meta("lariv.html_template", "69594f49-91ea-45f2-8a28-a11051d81810", "https://github.com/lariv-in/lariv/plugins/html_template"),
			meta("lariv.pgdb", "cd31135f-df64-4153-bdba-e6b7046de967", "https://github.com/lariv-in/lariv/plugins/pgdb"),
			meta("lariv.migration", "4cbeb23e-f98f-4e8c-9452-d5fdb8062881", "https://github.com/lariv-in/lariv/plugins/migration"),
			meta("lariv.http_server", "13d02b15-5b90-45f4-9530-8531cd408486", "https://github.com/lariv-in/lariv/plugins/http_server"),
			meta("lariv.web_components", "d9e07f18-cbd7-4018-88a7-45b66b7ff49c", "https://github.com/lariv-in/lariv/plugins/web_components"),
			meta("lariv.users", "7edd2810-b778-4441-84b1-d25c3b25ea47", "https://github.com/lariv-in/lariv/plugins/users"),
			meta("lariv.dashboard", "cd33d91e-9170-4796-9cd0-7f71a9b6dd3e", "https://github.com/lariv-in/lariv/plugins/dashboard"),
			meta("lariv.codemirror", "d6047760-0819-4294-b095-78bca2edfd61", "https://github.com/lariv-in/lariv/plugins/lariv_codemirror"),
			meta("lariv.milkdown", "c63aabad-1581-46fa-8e4e-c484b49c9bf1", "https://github.com/lariv-in/lariv/plugins/lariv_milkdown"),
			meta("lariv.markdown", "478366aa-2a57-4073-9c73-2251e6ed8be9", "https://github.com/lariv-in/lariv/plugins/lariv_markdown"),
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
					larivmilkdownlib.RegisterMilkdownRoutePhaseMeta,
					larivmilkdownlib.RegisterMilkdownComponentPhaseMeta,
				},
			},
		},
	}
}

// meta constructs a v0.0.1 PluginMeta dependency descriptor.
func meta(name, fingerprint, url string) core.PluginMeta {
	return core.PluginMeta{
		Name:        name,
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse(fingerprint),
		Url:         url,
	}
}
