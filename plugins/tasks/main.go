// Command main exports the lariv.tasks dynamic plugin (.so) for core/cmd.
package main

import (
	"github.com/lariv-in/lariv/core"
	"github.com/lariv-in/lariv/plugins/tasks/lib"
)

// GetPlugin returns the lariv.tasks plugin descriptor from plugins/tasks/lib.
func GetPlugin() core.Plugin {
	return lib.GetPlugin()
}
