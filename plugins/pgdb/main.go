// Command main builds the lariv.pgdb Go plugin shared library exposing GetPlugin.
package main

import (
	"github.com/lariv-in/lariv/core"
	"github.com/lariv-in/lariv/plugins/pgdb/lib"
)

// GetPlugin returns the lariv.pgdb plugin definition for the Lariv runtime.
func GetPlugin() core.Plugin {
	return lib.GetPlugin()
}
