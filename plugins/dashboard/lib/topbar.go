package lib

import (
	"context"

	"github.com/a-h/templ"
	"github.com/lariv-in/lariv/core"
	"github.com/lariv-in/lariv/plugins/dashboard/lib/fragments"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

const (
	// fragLaunchpadButton is the HTML fragment handler that renders the Apps button.
	fragLaunchpadButton = "lariv.dashboard.launchpad_button"
	// launchpadButtonKey names the Apps button in the topbar button collection.
	launchpadButtonKey = "dashboard.launchpad"
)

// installTopbarButton registers the Apps button's fragment handler and adds it to the topbar
// collection, so every page's topbar shows it. Note: Install does not currently invoke this helper.
func installTopbarButton(app *core.App) error {
	if err := httplib.Register(app, fragLaunchpadButton, httplib.HTMLFragFunc(renderLaunchpadButton)); err != nil {
		return err
	}
	return webcomponents.AddTopbarButton(app, webcomponents.TopbarButton{
		Key:      launchpadButtonKey,
		Fragment: fragLaunchpadButton,
	})
}

// renderLaunchpadButton shows the Apps button only to logged-in viewers. Guests get no button.
func renderLaunchpadButton(app *core.App, ctx context.Context) templ.Component {
	roleOf, err := usersRole(app)
	if err != nil {
		return fragments.Fail(err)
	}
	if _, _, loggedIn := roleOf(ctx); !loggedIn {
		return nil
	}
	href, err := httplib.Path(app, routeOwner, nameLaunchpad)
	if err != nil {
		return fragments.Fail(err)
	}
	return fragments.LaunchpadButton(href)
}
