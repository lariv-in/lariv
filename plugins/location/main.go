// Command main exports the lariv.location dynamic plugin (.so) for core/cmd.
package main

import (
	"github.com/lariv-in/lariv/core"
	"github.com/lariv-in/lariv/plugins/location/lib"
)

// GetPlugin returns the lariv.location plugin descriptor looked up by core/cmd.
func GetPlugin() core.Plugin {
	return lib.GetPlugin()
}
