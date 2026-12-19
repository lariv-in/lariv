// Package lib is the lariv.phase_stream plugin. It opens a temporary Unix
// domain socket, prints its path to stdout, and streams newline-delimited JSON
// core.PhaseEvent records from a core.PhaseHook until shutdown.
//
// Bus keys used by this plugin:
//
//	core.total_phases  int (read): used to emit the initial begin/running event
//	                   for ProvideStreamPhase itself.
//	phase_stream.hub   *streamHub (write/read): internal socket broadcast hub
//	                   managed by ProvideStreamPhase.
package lib

import (
	"github.com/google/uuid"
	"github.com/lariv-in/lariv/core"
)

const (
	pluginName = "lariv.phase_stream"
	phaseName  = "lariv.phase_stream.provide"
)

// ProvideStreamPhaseMeta identifies the Provide phase that starts the Unix
// domain socket stream hub and cleans it up during teardown.
var ProvideStreamPhaseMeta = core.PhaseMeta{
	Name:        phaseName,
	Version:     "v0.0.1",
	Fingerprint: uuid.MustParse("7a1c9e2b-5d4f-4b8a-8c3e-1f6d2b9a4e70"),
	Url:         "https://github.com/lariv-in/lariv/plugins/phase_stream",
}

// GetPlugin returns the lariv.phase_stream plugin definition.
// It has no dependencies, defines ProvideStreamPhase, and attaches a
// core.PhaseHook that broadcasts lifecycle transitions to connected clients.
func GetPlugin() core.Plugin {
	return core.Plugin{
		PluginMeta: core.PluginMeta{
			Name:        pluginName,
			Version:     "v0.0.1",
			Fingerprint: uuid.MustParse("3e8b4c9a-1f2d-4a6e-9b3c-7d5f1e2a8c04"),
			Url:         "https://github.com/lariv-in/lariv/plugins/phase_stream",
		},
		Provide: []core.Phase{
			{
				PhaseInterface: ProvideStreamPhase{},
				PhaseMeta:      ProvideStreamPhaseMeta,
			},
		},
		PhaseHooks: []core.PhaseHook{
			streamPhaseHook,
		},
	}
}
