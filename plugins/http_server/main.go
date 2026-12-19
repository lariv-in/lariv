// Command main builds the lariv.http_server plugin as a Go shared library (.so).
package main

import (
	"github.com/lariv-in/lariv/core"
	"github.com/lariv-in/lariv/plugins/http_server/lib"
)

// GetPlugin is the dynamic plugin entrypoint looked up by core/cmd.
func GetPlugin() core.Plugin {
	return lib.GetPlugin()
}
