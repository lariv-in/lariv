// Command main exports the lariv.html_template dynamic plugin (.so) for core/cmd.
package main

import (
	"github.com/lariv-in/lariv/core"
	"github.com/lariv-in/lariv/plugins/html_template/lib"
)

// GetPlugin returns the lariv.html_template core.Plugin definition.
func GetPlugin() core.Plugin {
	return lib.GetPlugin()
}
