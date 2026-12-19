// Command main exports the lariv.net_rpc dynamic plugin (.so) for core/cmd.
package main

import (
	"github.com/lariv-in/lariv/core"
	"github.com/lariv-in/lariv/plugins/net_rpc/lib"
)

// GetPlugin returns the lariv.net_rpc core.Plugin definition.
func GetPlugin() core.Plugin {
	return lib.GetPlugin()
}
