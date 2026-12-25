package lib_test

import (
	"fmt"

	"github.com/lariv-in/lariv/core"
	hridcardsenv "github.com/lariv-in/lariv/plugins/hr_id_cards_script_env/lib"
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
	_ = hridcardsenv.Install(app)
	fmt.Println("script:", scriptNames)
	fmt.Println("hitl:", hitlNames)
	// Output:
	// script: [get_id_card_preferences]
	// hitl: [update_id_card_preferences]
}
