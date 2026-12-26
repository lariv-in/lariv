package lib_test

import (
	"fmt"

	"github.com/lariv-in/lariv/core"
	democommon "github.com/lariv-in/lariv/plugins/demo_common/lib"
	httpserver "github.com/lariv-in/lariv/plugins/http_server/lib"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

func ExampleInstall() {
	app := &core.App{}
	app.SetItem(&map[string]httpserver.HTMLFrag{}, "html_frags")
	links := map[string]any{}
	app.SetItem(&links, "users", "login_links")
	webcomponents.SeedHeadNodes(app)

	if err := democommon.Install(app); err != nil {
		panic(err)
	}
	fmt.Println(links[democommon.FragLoginPrefill])
	// Output:
	// lariv.demo_common.login_prefill
}
