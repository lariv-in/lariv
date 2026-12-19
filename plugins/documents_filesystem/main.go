// Command main exports the lariv.documents_filesystem dynamic plugin (.so) for core/cmd.
package main

import (
	"github.com/lariv-in/lariv/core"
	"github.com/lariv-in/lariv/plugins/documents_filesystem/lib"
)

// GetPlugin returns the lariv.documents_filesystem plugin descriptor looked up by core/cmd.
func GetPlugin() core.Plugin {
	return lib.GetPlugin()
}
