package lib

import (
	"github.com/google/uuid"
	"github.com/lariv-in/lariv/core"
	httpserverlib "github.com/lariv-in/lariv/plugins/http_server/lib"
	userslib "github.com/lariv-in/lariv/plugins/users/lib"
	webcomponentslib "github.com/lariv-in/lariv/plugins/web_components/lib"
)

var (
	// ProvidePhaseMeta identifies the Provide phase that registers the lariv-notifications-button component.
	ProvidePhaseMeta = core.PhaseMeta{
		Name:        "lariv.notifications.provide",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("d01682cc-4e40-4c25-9e0f-520605444cfc"),
		Url:         "https://github.com/lariv-in/lariv/plugins/notifications",
	}
	// RegisterPhaseMeta identifies the Register phase that installs the topbar button and fragment.
	RegisterPhaseMeta = core.PhaseMeta{
		Name:        "lariv.notifications.register",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("b674b387-f982-444c-919e-4c5820f63ae8"),
		Url:         "https://github.com/lariv-in/lariv/plugins/notifications",
	}
)

// GetPlugin returns the lariv.notifications plugin definition, dependencies, and lifecycle phases.
func GetPlugin() core.Plugin {
	return core.Plugin{
		Name:        "lariv.notifications",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("3c0c3acd-4155-45ad-b103-a9d48569abaa"),
		Url:         "https://github.com/lariv-in/lariv/plugins/notifications",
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
