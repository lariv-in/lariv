// Command main exports the lariv.pwa dynamic plugin (.so) for core/cmd.
package main

import (
	"github.com/lariv-in/lariv/core"
	"github.com/lariv-in/lariv/plugins/pwa/lib"
)

// GetPlugin returns the lariv.pwa plugin definition.
func GetPlugin() core.Plugin {
	return lib.GetPlugin()
}
