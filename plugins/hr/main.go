// Command main exports the lariv.hr dynamic plugin (.so) for core/cmd.
package main

import (
	"github.com/lariv-in/lariv/core"
	"github.com/lariv-in/lariv/plugins/hr/lib"
)

// GetPlugin returns the lariv.hr plugin descriptor.
func GetPlugin() core.Plugin {
	return lib.GetPlugin()
}
