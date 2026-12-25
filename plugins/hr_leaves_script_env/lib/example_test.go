package lib_test

import (
	"fmt"
	"sort"

	"github.com/lariv-in/lariv/core"
	hrleavesenv "github.com/lariv-in/lariv/plugins/hr_leaves_script_env/lib"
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
	_ = hrleavesenv.Install(app)
	sort.Strings(scriptNames)
	sort.Strings(hitlNames)
	fmt.Println("script bindings:", len(scriptNames))
	fmt.Println("hitl bindings:", len(hitlNames))
	// Output:
	// script bindings: 11
	// hitl bindings: 12
}
