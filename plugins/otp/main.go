// Command main exports the lariv.otp dynamic plugin (.so) for core/cmd.
package main

import (
	"github.com/lariv-in/lariv/core"
	"github.com/lariv-in/lariv/plugins/otp/lib"
)

// GetPlugin returns the lariv.otp plugin definition exported to the dynamic loader.
func GetPlugin() core.Plugin {
	return lib.GetPlugin()
}
