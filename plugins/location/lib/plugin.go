package lib

import (
	"github.com/google/uuid"
	"github.com/lariv-in/lariv/core"
	httpserverlib "github.com/lariv-in/lariv/plugins/http_server/lib"
	userslib "github.com/lariv-in/lariv/plugins/users/lib"
	webcomponentslib "github.com/lariv-in/lariv/plugins/web_components/lib"
)

var (
	// ProvidePhaseMeta identifies the Provide phase that registers the lariv-location-button component.
	ProvidePhaseMeta = core.PhaseMeta{
		Name:        "lariv.location.provide",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("706aa3cd-cb96-496a-8216-8444ae898a6e"),
		Url:         "https://github.com/lariv-in/lariv/plugins/location",
	}
	// RegisterPhaseMeta identifies the Register phase that installs the topbar button and fragment.
	RegisterPhaseMeta = core.PhaseMeta{
		Name:        "lariv.location.register",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("55474fe3-5524-49d5-a179-a2b89e707835"),
		Url:         "https://github.com/lariv-in/lariv/plugins/location",
	}
)

// GetPlugin returns the lariv.location plugin definition, dependencies, and lifecycle phases.
func GetPlugin() core.Plugin {
	return core.Plugin{
		Name:        "lariv.location",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("fb7ab302-afcf-43ad-90a0-5cda1c5bc8f3"),
		Url:         "https://github.com/lariv-in/lariv/plugins/location",
		Dependencies: []core.PluginMeta{
			{
				Name:        "lariv.html_template",
				Version:     "v0.0.1",
				Fingerprint: uuid.MustParse("69594f49-91ea-45f2-8a28-a11051d81810"),
				Url:         "https://github.com/lariv-in/lariv/plugins/html_template",
			},
			{
				Name:        "lariv.http_server",
				Version:     "v0.0.1",
				Fingerprint: uuid.MustParse("13d02b15-5b90-45f4-9530-8531cd408486"),
				Url:         "https://github.com/lariv-in/lariv/plugins/http_server",
			},
			{
				Name:        "lariv.web_components",
				Version:     "v0.0.1",
				Fingerprint: uuid.MustParse("d9e07f18-cbd7-4018-88a7-45b66b7ff49c"),
				Url:         "https://github.com/lariv-in/lariv/plugins/web_components",
			},
			{
				Name:        "lariv.users",
				Version:     "v0.0.1",
				Fingerprint: uuid.MustParse("7edd2810-b778-4441-84b1-d25c3b25ea47"),
				Url:         "https://github.com/lariv-in/lariv/plugins/users",
			},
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
					httpserverlib.ProvideRoutesPhaseMeta,
					httpserverlib.ProvideHTMLFragsPhaseMeta,
					webcomponentslib.ProvideWebComponentsPhaseMeta,
					webcomponentslib.RegisterWebComponentsRoutePhaseMeta,
					userslib.RegisterPhaseMeta,
				},
			},
		},
	}
}
