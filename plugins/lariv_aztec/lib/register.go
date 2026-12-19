package lib

import (
	_ "embed"
	"strconv"

	"github.com/lariv-in/lariv/core"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

// Tag is the custom element registered by this plugin.
const Tag = "lariv-aztec"

//go:embed js/bwip-js-min.js
var bwipjsLibSource string

//go:embed js/lariv-aztec.js
var wrapperSource string

// ComponentSource returns the bundled bwip-js library plus the <lariv-aztec> element.
// Evaluating the UMD bundle with a local `self` object avoids ES module strict-mode
// `this === undefined` issues and returns `bwipjs` cleanly.
func ComponentSource() string {
	return "const bwipjs = (() => { const m = {}; new Function(\"self\", " + strconv.Quote(bwipjsLibSource) + ")(m); return m.bwipjs; })();\n" + wrapperSource
}

// RegisterPhase installs the <lariv-aztec> custom element into the web_components registry.
type RegisterPhase struct{}

// Begin registers the lariv-aztec web component on app.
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
