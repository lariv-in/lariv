// Package lib is the lariv.config plugin. It owns the shared ("config")
// registry on the *core.App bus and decodes plugin configuration sections from
// config.toml during the Run stage.
//
// Bus keys published by this plugin:
//
//	config  *map[string]any: TOML section name -> pointer to plugin config struct.
//	        Created in ProvideConfigPhase.Begin, decoded and optionally validated
//	        in ParseConfigPhase.Begin, and deleted in ProvideConfigPhase.End.
package lib

import (
	"github.com/google/uuid"
	"github.com/lariv-in/lariv/core"
)

var (
	// ProvideConfigPhaseMeta identifies the Provide phase that initializes the
	// ("config") map on the App bus.
	ProvideConfigPhaseMeta = core.PhaseMeta{
		Name:        "lariv.config.provide",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("08a6d90e-bf90-42b5-87d3-1cc440c8be16"),
		Url:         "https://github.com/lariv-in/lariv/plugins/config",
	}
	// ParseConfigPhaseMeta identifies the Run phase that decodes config.toml
	// into each registered plugin config struct and invokes Validator.Validate.
	ParseConfigPhaseMeta = core.PhaseMeta{
		Name:        "lariv.config.parse",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("8644c0d8-b268-4963-8de0-99e414b68204"),
		Url:         "https://github.com/lariv-in/lariv/plugins/config",
	}
)

// GetPlugin returns the lariv.config plugin definition.
// It has no plugin dependencies and defines ProvideConfigPhase (Provide) and
// ParseConfigPhase (Run).
func GetPlugin() core.Plugin {
	return core.Plugin{
		Name:        "lariv.config",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("8f8349e5-1d0e-4265-86b9-1ae4db49919d"),
		Url:         "https://github.com/lariv-in/lariv/plugins/config",
		Provide: []core.Phase{
			{
				PhaseInterface: ProvideConfigPhase{},
				PhaseMeta:      ProvideConfigPhaseMeta,
			},
		},
		Run: []core.Phase{
			{
				PhaseInterface: ParseConfigPhase{},
				PhaseMeta:      ParseConfigPhaseMeta,
				Dependencies:   []core.PhaseMeta{ProvideConfigPhaseMeta},
			},
		},
	}
}
