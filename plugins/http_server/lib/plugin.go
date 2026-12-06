package lib

import (
	"runtime"

	"github.com/google/uuid"
	"github.com/lariv-in/lariv/core"
	commandslib "github.com/lariv-in/lariv/plugins/commands/lib"
	configlib "github.com/lariv-in/lariv/plugins/config/lib"
)

var (
	ProvideRoutesPhaseMeta = core.PhaseMeta{
		Name:        "lariv.http_server.provide_routes",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("74bf7a9a-db4c-4e51-863b-b083b12f0e19"),
		Url:         "https://github.com/lariv-in/lariv/plugins/http_server",
	}
	ProvideHTMLFragsPhaseMeta = core.PhaseMeta{
		Name:        "lariv.http_server.provide_html_frags",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("061b4972-6517-4178-9d17-05f719dfbd7f"),
		Url:         "https://github.com/lariv-in/lariv/plugins/http_server",
	}
	RegisterConfigPhaseMeta = core.PhaseMeta{
		Name:        "lariv.http_server.register_config",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("fa4e026c-fc6a-4697-9e1c-a0459a2ef237"),
		Url:         "https://github.com/lariv-in/lariv/plugins/http_server",
	}
	RegisterServeCommandPhaseMeta = core.PhaseMeta{
		Name:        "lariv.http_server.register_serve_command",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("9889d92c-8c2b-4d90-99c7-39967ac2ee93"),
		Url:         "https://github.com/lariv-in/lariv/plugins/http_server",
	}
)

func GetPlugin() core.Plugin {
	return core.Plugin{
		Name:            "lariv.http_server",
		Version:         "v0.0.1",
		CompilerVersion: runtime.Version(),
		Fingerprint:     uuid.MustParse("13d02b15-5b90-45f4-9530-8531cd408486"),
		Url:             "https://github.com/lariv-in/lariv/plugins/http_server",
		Dependencies: []core.PluginMeta{
			{
				Name:            "lariv.html_template",
				Version:         "v0.0.1",
				CompilerVersion: runtime.Version(),
				Fingerprint:     uuid.MustParse("69594f49-91ea-45f2-8a28-a11051d81810"),
				Url:             "https://github.com/lariv-in/lariv/plugins/html_template",
			},
			{
				Name:            "lariv.config",
				Version:         "v0.0.1",
				CompilerVersion: runtime.Version(),
				Fingerprint:     uuid.MustParse("8f8349e5-1d0e-4265-86b9-1ae4db49919d"),
				Url:             "https://github.com/lariv-in/lariv/plugins/config",
			},
			{
				Name:            "lariv.commands",
				Version:         "v0.0.1",
				CompilerVersion: runtime.Version(),
				Fingerprint:     uuid.MustParse("ca7b6fc1-8851-4afb-adb1-90b76a3ac672"),
				Url:             "https://github.com/lariv-in/lariv/plugins/commands",
			},
		},
		Provide: []core.Phase{
			{
				PhaseInterface: ProvideRoutesPhase{},
				PhaseMeta:      ProvideRoutesPhaseMeta,
			},
			{
				PhaseInterface: ProvideHTMLFragsPhase{},
				PhaseMeta:      ProvideHTMLFragsPhaseMeta,
			},
		},
		Register: []core.Phase{
			{
				PhaseInterface: RegisterConfigPhase{},
				PhaseMeta:      RegisterConfigPhaseMeta,
				Dependencies:   []core.PhaseMeta{configlib.ProvideConfigPhaseMeta},
			},
			{
				PhaseInterface: RegisterServeCommandPhase{},
				PhaseMeta:      RegisterServeCommandPhaseMeta,
				Dependencies:   []core.PhaseMeta{commandslib.ProvideCommandsPhaseMeta},
			},
		},
	}
}
