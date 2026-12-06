package lib

import (
	"strings"
	"testing"

	"github.com/lariv-in/lariv/core"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

func TestRegisterQRCodeComponent(t *testing.T) {
	app := &core.App{}
	app.SetItem(&map[string]webcomponents.Component{}, "web_components")

	if err := (RegisterPhase{}).Begin(app); err != nil {
		t.Fatalf("RegisterPhase.Begin: %v", err)
	}
	reg, err := webcomponents.FromApp(app)
	if err != nil {
		t.Fatalf("FromApp: %v", err)
	}
	comp, ok := reg[Tag]
	if !ok {
		t.Fatalf("expected %q in web_components registry", Tag)
	}
	for _, want := range []string{"QRCode", `customElements.define("lariv-qrcode"`, "toSvg("} {
		if !strings.Contains(comp.Source, want) {
			t.Errorf("component source missing %q", want)
		}
	}
}
