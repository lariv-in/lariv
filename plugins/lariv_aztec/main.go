// Command main exports the lariv.aztec dynamic plugin (.so) for core/cmd.
package main

import (
	"github.com/lariv-in/lariv/core"
	"github.com/lariv-in/lariv/plugins/lariv_aztec/lib"
)

// GetPlugin returns the lariv.aztec plugin definition for dynamic loading.
func GetPlugin() core.Plugin {
	return lib.GetPlugin()
}
