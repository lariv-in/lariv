// Command main exports the lariv.logging dynamic plugin (.so) for core/cmd.
package main

import (
	"github.com/lariv-in/lariv/core"
	"github.com/lariv-in/lariv/plugins/logging/lib"
)

// GetPlugin returns the lariv.logging plugin definition exported to the dynamic loader.
func GetPlugin() core.Plugin {
	return lib.GetPlugin()
}
