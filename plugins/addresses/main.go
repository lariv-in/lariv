// Command main exports the lariv.addresses dynamic plugin (.so) for core/cmd.
package main

import (
	"github.com/lariv-in/lariv/core"
	"github.com/lariv-in/lariv/plugins/addresses/lib"
)

// GetPlugin returns the lariv.addresses plugin definition exported to the dynamic loader.
func GetPlugin() core.Plugin {
	return lib.GetPlugin()
}
