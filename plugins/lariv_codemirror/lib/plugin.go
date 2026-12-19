package lib

import (
	"github.com/google/uuid"
	"github.com/lariv-in/lariv/core"
	webcomponentslib "github.com/lariv-in/lariv/plugins/web_components/lib"
)

var (
	// ProvideCodemirrorPhaseMeta identifies the phase that seeds codemirror.languages,
	// registers the editor custom elements, and writes the 9 default language sources.
	ProvideCodemirrorPhaseMeta = core.PhaseMeta{
		Name:        "lariv.codemirror.provide",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("50eaa4cc-82e7-4d5e-a848-7e2a2bafe00b"),
		Url:         "https://github.com/lariv-in/lariv/plugins/lariv_codemirror",
	}
	// RegisterCodemirrorPhaseMeta identifies the phase that registers all language modules
	// on codemirror.languages with lariv.web_components and repins import versions.
	RegisterCodemirrorPhaseMeta = core.PhaseMeta{
		Name:        "lariv.codemirror.register",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("17d8ee7f-4b7f-4029-8181-ce63e26b6634"),
		Url:         "https://github.com/lariv-in/lariv/plugins/lariv_codemirror",
	}
)

// GetPlugin returns the lariv.codemirror plugin definition and its Provide/Register phases.
func GetPlugin() core.Plugin {
	return core.Plugin{
		Name:        "lariv.codemirror",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("d6047760-0819-4294-b095-78bca2edfd61"),
		Url:         "https://github.com/lariv-in/lariv/plugins/lariv_codemirror",
		Dependencies: []core.PluginMeta{
			{
				Name:        "lariv.web_components",
				Version:     "v0.0.1",
				Fingerprint: uuid.MustParse("d9e07f18-cbd7-4018-88a7-45b66b7ff49c"),
				Url:         "https://github.com/lariv-in/lariv/plugins/web_components",
			},
		},
		Provide: []core.Phase{
			{
				PhaseInterface: ProvideCodemirrorPhase{},
				PhaseMeta:      ProvideCodemirrorPhaseMeta,
			},
		},
		Register: []core.Phase{
			{
				PhaseInterface: RegisterCodemirrorPhase{},
				PhaseMeta:      RegisterCodemirrorPhaseMeta,
				Dependencies: []core.PhaseMeta{
					ProvideCodemirrorPhaseMeta,
					webcomponentslib.ProvideWebComponentsPhaseMeta,
				},
			},
		},
	}
}
