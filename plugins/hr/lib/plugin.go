package lib

import (
	"github.com/google/uuid"
	"github.com/lariv-in/lariv/core"
	addresseslib "github.com/lariv-in/lariv/plugins/addresses/lib"
	bankaccountslib "github.com/lariv-in/lariv/plugins/bank_accounts/lib"
	dashboardlib "github.com/lariv-in/lariv/plugins/dashboard/lib"
	filesystemlib "github.com/lariv-in/lariv/plugins/filesystem/lib"
	httpserverlib "github.com/lariv-in/lariv/plugins/http_server/lib"
	larivcodemirrorlib "github.com/lariv-in/lariv/plugins/lariv_codemirror/lib"
	migrationlib "github.com/lariv-in/lariv/plugins/migration/lib"
	otplib "github.com/lariv-in/lariv/plugins/otp/lib"
	pgdblib "github.com/lariv-in/lariv/plugins/pgdb/lib"
	userslib "github.com/lariv-in/lariv/plugins/users/lib"
	webcomponentslib "github.com/lariv-in/lariv/plugins/web_components/lib"
)

var (
	// ProvidePhaseMeta identifies the Provide phase that seeds HR extension maps on core.App.
	ProvidePhaseMeta = core.PhaseMeta{
		Name:        "lariv.hr.provide",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("0553a2cc-f070-45f1-a79b-84965c727da5"),
		Url:         "https://github.com/lariv-in/lariv/plugins/hr",
	}
	// RegisterPhaseMeta identifies the Register phase that installs HR models, migrations, services, fragments, routes, extensions, and the dashboard tile.
	RegisterPhaseMeta = core.PhaseMeta{
		Name:        "lariv.hr.register",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("3d5db0d1-f475-4138-a548-3937821e7d5d"),
		Url:         "https://github.com/lariv-in/lariv/plugins/hr",
	}
)

// GetPlugin returns the lariv.hr plugin descriptor with its dependencies and lifecycle phases.
func GetPlugin() core.Plugin {
	return core.Plugin{
		Name:        "lariv.hr",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("d8021f80-2c78-4979-b5a1-716ab84d74f1"),
		Url:         "https://github.com/lariv-in/lariv/plugins/hr",
		Dependencies: []core.PluginMeta{
			meta("lariv.html_template", "69594f49-91ea-45f2-8a28-a11051d81810", "https://github.com/lariv-in/lariv/plugins/html_template"),
			meta("lariv.pgdb", "cd31135f-df64-4153-bdba-e6b7046de967", "https://github.com/lariv-in/lariv/plugins/pgdb"),
			meta("lariv.migration", "4cbeb23e-f98f-4e8c-9452-d5fdb8062881", "https://github.com/lariv-in/lariv/plugins/migration"),
			meta("lariv.http_server", "13d02b15-5b90-45f4-9530-8531cd408486", "https://github.com/lariv-in/lariv/plugins/http_server"),
			meta("lariv.web_components", "d9e07f18-cbd7-4018-88a7-45b66b7ff49c", "https://github.com/lariv-in/lariv/plugins/web_components"),
			meta("lariv.users", "7edd2810-b778-4441-84b1-d25c3b25ea47", "https://github.com/lariv-in/lariv/plugins/users"),
			meta("lariv.dashboard", "cd33d91e-9170-4796-9cd0-7f71a9b6dd3e", "https://github.com/lariv-in/lariv/plugins/dashboard"),
			meta("lariv.filesystem", "9d9d86f2-a618-42a3-a86a-f21c0d409fcb", "https://github.com/lariv-in/lariv/plugins/filesystem"),
			meta("lariv.codemirror", "d6047760-0819-4294-b095-78bca2edfd61", "https://github.com/lariv-in/lariv/plugins/lariv_codemirror"),
			meta("lariv.otp", "0cf7c4a1-ecb8-4393-87b0-7d87c39ba655", "https://github.com/lariv-in/lariv/plugins/otp"),
			meta("lariv.bank_accounts", "59165b39-004a-446d-a5f0-9da3f956fdcb", "https://github.com/lariv-in/lariv/plugins/bank_accounts"),
			meta("lariv.addresses", "6ee92015-919a-43ec-92c1-ece02aa1bb78", "https://github.com/lariv-in/lariv/plugins/addresses"),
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
					filesystemlib.ProvideFilesystemPhaseMeta,
					filesystemlib.RegisterPhaseMeta,
					larivcodemirrorlib.ProvideCodemirrorPhaseMeta,
					larivcodemirrorlib.RegisterCodemirrorPhaseMeta,
					otplib.ProvideOTPPhaseMeta,
					otplib.RegisterPhaseMeta,
					bankaccountslib.RegisterPhaseMeta,
					addresseslib.RegisterPhaseMeta,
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
