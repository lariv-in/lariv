// Command main exports the lariv.todo dynamic plugin (.so) for core/cmd.
package main

import (
	"github.com/lariv-in/lariv/core"
	"github.com/lariv-in/lariv/plugins/todo/lib"
)

// GetPlugin returns the lariv.todo plugin definition exported by the .so module.
func GetPlugin() core.Plugin {
	return lib.GetPlugin()
}
