// Command main builds the lariv.dashboard plugin as a Go shared library (.so).
package main

import (
	"github.com/lariv-in/lariv/core"
	"github.com/lariv-in/lariv/plugins/dashboard/lib"
)

// GetPlugin is the dynamic plugin entrypoint looked up by core/cmd.
func GetPlugin() core.Plugin {
	return lib.GetPlugin()
}
