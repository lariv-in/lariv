package lib

import (
	"context"

	"github.com/a-h/templ"
	"github.com/lariv-in/lariv/core"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	"github.com/lariv-in/lariv/plugins/notifications/lib/fragments"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

const (
	fragButton = "lariv." + busNamespace + ".button"
	buttonKey  = busNamespace + ".permission"
)

// installButton registers the fragment before pinning the topbar entry so render lookups succeed.
func installButton(app *core.App) error {
	if err := httplib.Register(app, fragButton, httplib.HTMLFragFunc(renderButton)); err != nil {
		return err
	}
	return webcomponents.AddTopbarButton(app, webcomponents.TopbarButton{
		Key:      buttonKey,
		Order:    40,
		Fragment: fragButton,
	})
}

// renderButton returns nil for unauthenticated viewers so the topbar omits the button entirely.
func renderButton(app *core.App, ctx context.Context) templ.Component {
	if !signedIn(app, ctx) {
		return nil
	}
	var scriptSrc string
	if reg, err := webcomponents.FromApp(app); err == nil {
		if comp, ok := reg[notificationsInitTag]; ok {
			if src, err := webcomponents.ScriptPath(app, comp); err == nil {
				scriptSrc = src
			}
		}
	}
	return fragments.Button(scriptSrc)
}

// signedIn resolves users.current_user without importing lariv.users's runtime helpers.
func signedIn(app *core.App, ctx context.Context) bool {
	fn, ok := app.GetItem[func(context.Context) (int64, string, bool, bool)]("users", "current_user")
	if !ok || fn == nil {
		return false
	}
	id, _, _, ok := fn(ctx)
	return ok && id != 0
}
