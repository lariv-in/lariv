package lib_test

import (
	"fmt"

	"github.com/lariv-in/lariv/core"
	commandslib "github.com/lariv-in/lariv/plugins/commands/lib"
	"github.com/spf13/cobra"
)

func ExampleRegister() {
	app := &core.App{}
	provide := commandslib.ProvideCommandsPhase{}
	_ = provide.Begin(app)
	defer provide.End(app)

	err := commandslib.Register(app, &cobra.Command{Use: "serve", Short: "Start HTTP server"})
	dupErr := commandslib.Register(app, &cobra.Command{Use: "serve"})
	reg, _ := app.GetItem[*map[string]*cobra.Command]("commands")

	fmt.Println("first:", err)
	fmt.Println("duplicate:", dupErr)
	fmt.Println("registered:", (*reg)["serve"].Short)

	// Output:
	// first: <nil>
	// duplicate: command "serve" is already registered
	// registered: Start HTTP server
}
