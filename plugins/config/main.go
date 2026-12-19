// Command main exports the lariv.config dynamic plugin (.so) for core/cmd.
package main

import (
	"github.com/lariv-in/lariv/core"
	"github.com/lariv-in/lariv/plugins/config/lib"
)

// GetPlugin returns the lariv.config core.Plugin definition.
func GetPlugin() core.Plugin {
	return lib.GetPlugin()
}
