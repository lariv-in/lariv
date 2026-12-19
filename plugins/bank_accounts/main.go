// Command main exports the lariv.bank_accounts dynamic plugin (.so) for core/cmd.
package main

import (
	"github.com/lariv-in/lariv/core"
	"github.com/lariv-in/lariv/plugins/bank_accounts/lib"
)

// GetPlugin returns the lariv.bank_accounts plugin definition exported to the dynamic loader.
func GetPlugin() core.Plugin {
	return lib.GetPlugin()
}
