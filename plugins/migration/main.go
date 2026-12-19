// Command main exports the lariv.migration dynamic plugin (.so) for core/cmd.
package main

import (
	"github.com/lariv-in/lariv/core"
	"github.com/lariv-in/lariv/plugins/migration/lib"
)

// GetPlugin returns the lariv.migration core.Plugin definition.
func GetPlugin() core.Plugin {
	return lib.GetPlugin()
}
