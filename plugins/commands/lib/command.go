package lib

import (
	"errors"
	"fmt"

	"github.com/lariv-in/lariv/core"
	"github.com/spf13/cobra"
)

// Register stores cmd on the app bus under cmd.Name().
// It rejects a nil command, an empty name, a missing registry, and a duplicate name.
func Register(app *core.App, cmd *cobra.Command) error {
	if cmd == nil {
		return errors.New("cobra command is nil")
	}
	name := cmd.Name()
	if name == "" {
		return errors.New("cobra command name is empty")
	}

	reg, ok := app.GetItem[*map[string]*cobra.Command]("commands")
	if !ok {
		return errors.New("commands not found in the app bus; is lariv.commands installed?")
	}
	if _, exists := (*reg)[name]; exists {
		return fmt.Errorf("command %q is already registered", name)
	}

	(*reg)[name] = cmd
	return nil
}
