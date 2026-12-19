package lib_test

import (
	"fmt"
	"strings"

	"github.com/lariv-in/lariv/core"
	qrlib "github.com/lariv-in/lariv/plugins/lariv_qrcodejs/lib"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

func ExampleRegisterPhase() {
	app := &core.App{}
	app.SetItem(&map[string]webcomponents.Component{}, "web_components")

	if err := (qrlib.RegisterPhase{}).Begin(app); err != nil {
		fmt.Println("error:", err)
		return
	}
	reg, err := webcomponents.FromApp(app)
	if err != nil {
		fmt.Println("error:", err)
		return
	}
	comp := reg[qrlib.Tag]
	fmt.Println("tag:", comp.Tag)
	fmt.Println("has version:", comp.Version != "")
	fmt.Println("defines element:", strings.Contains(comp.Source, `customElements.define("lariv-qrcode"`))
	// Output:
	// tag: lariv-qrcode
	// has version: true
	// defines element: true
}

func ExampleComponentSource() {
	src := qrlib.ComponentSource()
	fmt.Println("wraps QRCode:", strings.HasPrefix(src, "const QRCode ="))
	fmt.Println("exposes toSvg:", strings.Contains(src, "static toSvg(text)"))
	fmt.Println("uses level H:", strings.Contains(src, "QRCode.CorrectLevel.H"))
	// Output:
	// wraps QRCode: true
	// exposes toSvg: true
	// uses level H: true
}
