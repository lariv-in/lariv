// Command main exports the lariv.web_components dynamic plugin (.so) for core/cmd.
package main

import (
	"github.com/lariv-in/lariv/core"
	"github.com/lariv-in/lariv/plugins/web_components/lib"
)

// GetPlugin returns the lariv.web_components core.Plugin definition.
func GetPlugin() core.Plugin {
	return lib.GetPlugin()
}
