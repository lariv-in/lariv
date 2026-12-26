// Command main exports the lariv.demo_common dynamic plugin (.so) for core/cmd.
package main

import (
	"github.com/lariv-in/lariv/core"
	"github.com/lariv-in/lariv/plugins/demo_common/lib"
)

// GetPlugin returns the lariv.demo_common plugin definition for the Lariv runtime.
func GetPlugin() core.Plugin {
	return lib.GetPlugin()
}
