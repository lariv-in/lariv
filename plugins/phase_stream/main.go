// Command main exports the lariv.phase_stream dynamic plugin (.so) for core/cmd.
package main

import (
	"github.com/lariv-in/lariv/core"
	"github.com/lariv-in/lariv/plugins/phase_stream/lib"
)

// GetPlugin returns the lariv.phase_stream core.Plugin definition.
func GetPlugin() core.Plugin {
	return lib.GetPlugin()
}
