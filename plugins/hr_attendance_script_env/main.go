// Command main exports the lariv.hr_attendance_script_env dynamic plugin (.so) for core/cmd.
package main

import (
	"github.com/lariv-in/lariv/core"
	"github.com/lariv-in/lariv/plugins/hr_attendance_script_env/lib"
)

// GetPlugin returns the lariv.hr_attendance_script_env core.Plugin definition.
func GetPlugin() core.Plugin {
	return lib.GetPlugin()
}
