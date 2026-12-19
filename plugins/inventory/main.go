// Command main exports the lariv.inventory dynamic plugin (.so) for core/cmd.
package main

import (
	"github.com/lariv-in/lariv/core"
	"github.com/lariv-in/lariv/plugins/inventory/lib"
)

// GetPlugin returns the lariv.inventory plugin definition loaded by core/cmd.
func GetPlugin() core.Plugin {
	return lib.GetPlugin()
}
