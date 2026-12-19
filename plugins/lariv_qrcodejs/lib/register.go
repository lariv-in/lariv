package lib

import (
	_ "embed"
	"strconv"

	"github.com/lariv-in/lariv/core"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

// Tag is the custom element registered by this plugin.
const Tag = "lariv-qrcode"

//go:embed js/qrcode.min.js
var qrcodeLibSource string

//go:embed js/lariv-qrcode.js
var wrapperSource string

// ComponentSource returns the bundled qrcodejs library plus the <lariv-qrcode> element.
// qrcode.min.js is a non-strict script that expects `this` in bare function calls;
// evaluating it via new Function avoids ES module strict-mode `this === undefined`.
func ComponentSource() string {
	return "const QRCode = new Function(" + strconv.Quote(qrcodeLibSource+"\nreturn QRCode;") + ")();\n" + wrapperSource
}

// RegisterPhase installs the <lariv-qrcode> custom element into the web_components registry.
type RegisterPhase struct{}

// Begin registers the lariv-qrcode web component on app.
func (RegisterPhase) Begin(app *core.App) error {
	return webcomponents.Register(app, webcomponents.Component{
		Tag:    Tag,
		Source: ComponentSource(),
	})
}

// End is a no-op; the registered component lives until web_components tears down its registry.
func (RegisterPhase) End(app *core.App) error {
	return nil
}
