// Package lib implements the lariv.jsondiff plugin, which embeds the bundled
// jsondiffpatch-based <lariv-json-diff> custom element and registers it in the
// web_components registry during the Provide phase.
//
// Bus keys written:
//   - ("web_components") via webcomponents.Register: adds the "lariv-json-diff" entry.
package lib

import (
	"github.com/google/uuid"
	"github.com/lariv-in/lariv/core"
)

// ProvideJsonDiffPhaseMeta identifies the Provide phase that registers <lariv-json-diff>.
var ProvideJsonDiffPhaseMeta = core.PhaseMeta{
	Name:        "lariv.jsondiff.provide",
	Version:     "v0.0.1",
	Fingerprint: uuid.MustParse("1a38713e-d0e5-48d1-ac3e-3df1ac92ace0"),
	Url:         "https://github.com/lariv-in/lariv/plugins/lariv_jsondiff",
}

// GetPlugin returns the plugin metadata, dependencies, and lifecycle phases for lariv.jsondiff.
func GetPlugin() core.Plugin {
	return core.Plugin{
		Name:        "lariv.jsondiff",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("04dd6b41-1caa-48c6-b259-00931fdf5c0b"),
		Url:         "https://github.com/lariv-in/lariv/plugins/lariv_jsondiff",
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
				PhaseInterface: ProvideJsonDiffPhase{},
				PhaseMeta:      ProvideJsonDiffPhaseMeta,
			},
		},
	}
}
