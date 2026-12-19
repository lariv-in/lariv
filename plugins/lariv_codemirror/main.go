// Command main exports the lariv.codemirror dynamic plugin (.so) for core/cmd.
package main

import (
	"github.com/lariv-in/lariv/core"
	"github.com/lariv-in/lariv/plugins/lariv_codemirror/lib"
)

// GetPlugin returns the lariv.codemirror plugin definition.
func GetPlugin() core.Plugin {
	return lib.GetPlugin()
}
