package lib_test

import (
	"fmt"

	phasestreamlib "github.com/lariv-in/lariv/plugins/phase_stream/lib"
)

func ExampleGetPlugin() {
	p := phasestreamlib.GetPlugin()
	fmt.Println(p.Name, "provide:", len(p.Provide), "hooks:", len(p.PhaseHooks))
	// Output:
	// lariv.phase_stream provide: 1 hooks: 1
}
