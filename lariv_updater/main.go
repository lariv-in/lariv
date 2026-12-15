// Command lariv_updater is a Lariv application that accepts a signed binary
// over HTTP, writes it to the configured path and runs the restart command.
// Run it as `lariv_updater serve` next to a config.toml.
package main

import (
	"log"

	"github.com/lariv-in/lariv/core"
	commandslib "github.com/lariv-in/lariv/plugins/commands/lib"
	configlib "github.com/lariv-in/lariv/plugins/config/lib"
	httpserverlib "github.com/lariv-in/lariv/plugins/http_server/lib"

	updaterlib "github.com/lariv-in/lariv/lariv_updater/lib"
)

func main() {
	err := core.Run(
		configlib.GetPlugin(),
		commandslib.GetPlugin(),
		httpserverlib.GetPlugin(),
		updaterlib.GetPlugin(),
	)
	if err != nil {
		log.Fatal(err)
	}
}
