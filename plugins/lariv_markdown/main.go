// Command main exports the lariv.markdown dynamic plugin (.so) for core/cmd.
package main

import (
	"github.com/lariv-in/lariv/core"
	"github.com/lariv-in/lariv/plugins/lariv_markdown/lib"
)

// GetPlugin returns the lariv.markdown plugin definition for dynamic loading.
func GetPlugin() core.Plugin {
	return lib.GetPlugin()
}
