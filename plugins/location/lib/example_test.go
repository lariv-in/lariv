package lib_test

import (
	"bytes"
	"context"
	"fmt"
	"strings"

	"github.com/lariv-in/lariv/core"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	locationlib "github.com/lariv-in/lariv/plugins/location/lib"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

func ExampleInstall() {
	app := &core.App{}
	_ = httplib.ProvideHTMLFragsPhase{}.Begin(app)
	app.SetItem(&map[string]webcomponents.Component{}, "web_components")
	webcomponents.SeedTopbarButtons(app)

	_ = locationlib.RegisterComponents(app)
	_ = locationlib.Install(app)

	// Signed-in viewer sees the hidden custom element until JS confirms prompt state.
	app.SetItem(func(context.Context) (int64, string, bool, bool) {
		return 7, "member", false, true
	}, "users", "current_user")

	var signedIn bytes.Buffer
	_ = webcomponents.TopbarButtons(app).Render(httplib.ContextWithApp(context.Background(), app), &signedIn)

	// Unauthenticated viewer sees nothing.
	app.SetItem(func(context.Context) (int64, string, bool, bool) {
		return 0, "", false, false
	}, "users", "current_user")

	var guest bytes.Buffer
	_ = webcomponents.TopbarButtons(app).Render(httplib.ContextWithApp(context.Background(), app), &guest)

	reg, _ := webcomponents.FromApp(app)
	_, hasComponent := reg["lariv-location-init"]
	fmt.Println("component:", hasComponent)
	fmt.Println("signed-in:", strings.TrimSpace(signedIn.String()))
	fmt.Println("guest:", guest.String() == "")
	// Output:
	// component: true
	// signed-in: <lariv-button icon="map-pin" aria-label="Enable location" title="Enable location" shape="square" size="sm" hidden data-lariv-location-button></lariv-button>
	// guest: true
}
