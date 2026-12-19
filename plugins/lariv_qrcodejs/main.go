// Command main exports the lariv.qrcodejs dynamic plugin (.so) for core/cmd.
package main

import (
	"github.com/lariv-in/lariv/core"
	"github.com/lariv-in/lariv/plugins/lariv_qrcodejs/lib"
)

// GetPlugin returns the lariv.qrcodejs plugin definition for dynamic loading.
func GetPlugin() core.Plugin {
	return lib.GetPlugin()
}
