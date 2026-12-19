// Command main exports the lariv.finance_creditnotes dynamic plugin (.so) for core/cmd.
package main

import (
	"github.com/lariv-in/lariv/core"
	"github.com/lariv-in/lariv/plugins/finance_creditnotes/lib"
)

// GetPlugin returns the lariv.finance_creditnotes plugin definition loaded by core/cmd.
func GetPlugin() core.Plugin {
	return lib.GetPlugin()
}
