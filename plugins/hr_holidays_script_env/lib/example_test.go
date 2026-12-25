package lib_test

import (
	"fmt"
	"sort"

	"github.com/lariv-in/lariv/core"
	hrholenv "github.com/lariv-in/lariv/plugins/hr_holidays_script_env/lib"
	scriptenv "github.com/lariv-in/lariv/plugins/script_env/lib"
)

func ExampleInstall() {
	app := &core.App{}
	var scriptNames, hitlNames []string
	app.SetItem(scriptenv.RegisterContextualFunc(func(name, _ string, _ func(scriptenv.Ctx) scriptenv.Binding) {
		scriptNames = append(scriptNames, name)
	}), "script_env", "services", "register_contextual")
	app.SetItem(scriptenv.RegisterHITLFunc(func(b scriptenv.HITLBinding) error {
		hitlNames = append(hitlNames, b.Name)
		return nil
	}), "script_env", "services", "register_hitl")
	_ = hrholenv.Install(app)
	sort.Strings(scriptNames)
	sort.Strings(hitlNames)
	fmt.Println("script bindings:", len(scriptNames))
	fmt.Println("hitl:", hitlNames)
	// Output:
	// script bindings: 15
	// hitl: [delete_holiday delete_off_block delete_work_schedule]
}
