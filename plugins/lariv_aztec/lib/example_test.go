package lib_test

import (
	"fmt"
	"strings"

	"github.com/lariv-in/lariv/core"
	azteclib "github.com/lariv-in/lariv/plugins/lariv_aztec/lib"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

func ExampleRegisterPhase() {
	app := &core.App{}
	app.SetItem(&map[string]webcomponents.Component{}, "web_components")

	if err := (azteclib.RegisterPhase{}).Begin(app); err != nil {
		fmt.Println("error:", err)
		return
	}
	reg, err := webcomponents.FromApp(app)
	if err != nil {
		fmt.Println("error:", err)
		return
	}
	comp := reg[azteclib.Tag]
	fmt.Println("tag:", comp.Tag)
	fmt.Println("has version:", comp.Version != "")
	fmt.Println("defines element:", strings.Contains(comp.Source, `customElements.define("lariv-aztec"`))
	// Output:
	// tag: lariv-aztec
	// has version: true
	// defines element: true
}

func ExampleComponentSource() {
	src := azteclib.ComponentSource()
	fmt.Println("wraps bwipjs:", strings.HasPrefix(src, "const bwipjs ="))
	fmt.Println("exposes toSvg:", strings.Contains(src, "static toSvg(text, opts)"))
	fmt.Println("supports binary:", strings.Contains(src, "binarytext: true"))
	// Output:
	// wraps bwipjs: true
	// exposes toSvg: true
	// supports binary: true
}
