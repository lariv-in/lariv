package lib_test

import (
	"fmt"

	netrpclib "github.com/lariv-in/lariv/plugins/net_rpc/lib"
)

func ExampleGetPlugin() {
	p := netrpclib.GetPlugin()
	fmt.Println(p.Name, p.Dependencies[0].Name, len(p.Provide)+len(p.Register)+len(p.Run))
	// Output:
	// lariv.net_rpc lariv.html_template 0
}
