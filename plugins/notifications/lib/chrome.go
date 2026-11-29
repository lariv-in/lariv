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

func renderButton(app *core.App, ctx context.Context) templ.Component {
	if !signedIn(app, ctx) {
		return nil
	}
	return fragments.Button()
}

func signedIn(app *core.App, ctx context.Context) bool {
	fn, ok := app.GetItem[func(context.Context) (int64, string, bool, bool)]("users", "current_user")
	if !ok || fn == nil {
		return false
	}
	id, _, _, ok := fn(ctx)
	return ok && id != 0
}
