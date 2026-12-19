package lib_test

import (
	"fmt"
	"strings"

	"github.com/lariv-in/lariv/core"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	jsondifflib "github.com/lariv-in/lariv/plugins/lariv_jsondiff/lib"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

func ExampleRegisterComponents() {
	app := &core.App{}
	app.SetItem(&map[string]core.AppGetter[httplib.Route]{}, "routes")
	app.SetItem(&map[string]webcomponents.Component{}, "web_components")
	if err := webcomponents.RegisterRoutes(app); err != nil {
		fmt.Println("error:", err)
		return
	}
	if err := (jsondifflib.ProvideJsonDiffPhase{}).Begin(app); err != nil {
		fmt.Println("error:", err)
		return
	}
	reg, err := webcomponents.FromApp(app)
	if err != nil {
		fmt.Println("error:", err)
		return
	}
	comp := reg[jsondifflib.Tag]
	scriptPath, err := webcomponents.ScriptPath(app, comp)
	if err != nil {
		fmt.Println("error:", err)
		return
	}
	fmt.Println("tag:", comp.Tag)
	fmt.Println("has version:", comp.Version != "")
	fmt.Println("path prefix:", strings.HasPrefix(scriptPath, "/web-components/lariv-json-diff.js?v="))
	// Output:
	// tag: lariv-json-diff
	// has version: true
	// path prefix: true
}
