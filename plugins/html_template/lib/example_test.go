package lib_test

import (
	"fmt"

	htmltemplatelib "github.com/lariv-in/lariv/plugins/html_template/lib"
)

func ExampleGetPlugin() {
	p := htmltemplatelib.GetPlugin()
	fmt.Println(p.Name, p.Version, len(p.Dependencies), len(p.Provide)+len(p.Register)+len(p.Run))
	// Output:
	// lariv.html_template v0.0.1 0 0
}
