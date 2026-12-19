// Command main exports the lariv.llm_assistant dynamic plugin (.so) for core/cmd.
package main

import (
	"github.com/lariv-in/lariv/core"
	"github.com/lariv-in/lariv/plugins/llm_assistant/lib"
)

// GetPlugin returns the lariv.llm_assistant plugin descriptor for dynamic loading.
func GetPlugin() core.Plugin {
	return lib.GetPlugin()
}
