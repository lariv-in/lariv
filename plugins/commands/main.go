// Command main exports the lariv.commands dynamic plugin (.so) for core/cmd.
package main

import (
	"github.com/lariv-in/lariv/core"
	"github.com/lariv-in/lariv/plugins/commands/lib"
)

// GetPlugin returns the lariv.commands core.Plugin definition.
func GetPlugin() core.Plugin {
	return lib.GetPlugin()
}
