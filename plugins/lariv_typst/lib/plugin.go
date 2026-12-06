package lib

import (
	"runtime"

	"github.com/google/uuid"
	"github.com/lariv-in/lariv/core"
	httpserverlib "github.com/lariv-in/lariv/plugins/http_server/lib"
	webcomponentslib "github.com/lariv-in/lariv/plugins/web_components/lib"
)

var (
	RegisterTypstRoutePhaseMeta = core.PhaseMeta{
		Name:        "lariv.typst.register_route",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("7c1a2867-3d89-4df4-ab23-b8f010e70c61"),
		Url:         "https://github.com/lariv-in/lariv/plugins/lariv_typst",
	}
	RegisterTypstComponentPhaseMeta = core.PhaseMeta{
		Name:        "lariv.typst.register_component",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("00b16a80-e7f9-43bc-afac-ff242bdca67a"),
		Url:         "https://github.com/lariv-in/lariv/plugins/lariv_typst",
	}
)

func GetPlugin() core.Plugin {
	return core.Plugin{
		Name:            "lariv.typst",
		Version:         "v0.0.1",
		CompilerVersion: runtime.Version(),
		Fingerprint:     uuid.MustParse("577a6b92-f242-4cc7-a70f-76b7a5a428bf"),
		Url:             "https://github.com/lariv-in/lariv/plugins/lariv_typst",
		Dependencies: []core.PluginMeta{
			{
				Name:            "lariv.web_components",
				Version:         "v0.0.1",
				CompilerVersion: runtime.Version(),
				Fingerprint:     uuid.MustParse("d9e07f18-cbd7-4018-88a7-45b66b7ff49c"),
				Url:             "https://github.com/lariv-in/lariv/plugins/web_components",
			},
			{
				Name:            "lariv.http_server",
				Version:         "v0.0.1",
				CompilerVersion: runtime.Version(),
				Fingerprint:     uuid.MustParse("13d02b15-5b90-45f4-9530-8531cd408486"),
				Url:             "https://github.com/lariv-in/lariv/plugins/http_server",
			},
		},
		// The route is registered before the component, which needs its key to build asset URLs.
		Register: []core.Phase{
			{
				PhaseInterface: RegisterTypstRoutePhase{},
				PhaseMeta:      RegisterTypstRoutePhaseMeta,
				Dependencies: []core.PhaseMeta{
					httpserverlib.ProvideRoutesPhaseMeta,
					httpserverlib.ProvideHTMLFragsPhaseMeta,
					webcomponentslib.ProvideWebComponentsPhaseMeta,
				},
			},
			{
				PhaseInterface: RegisterTypstComponentPhase{},
				PhaseMeta:      RegisterTypstComponentPhaseMeta,
				Dependencies: []core.PhaseMeta{
					RegisterTypstRoutePhaseMeta,
					webcomponentslib.ProvideWebComponentsPhaseMeta,
				},
			},
		},
	}
}
