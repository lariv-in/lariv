package fragments

import (
	"context"
	"io"

	"github.com/a-h/templ"
	"github.com/lariv-in/lariv/core"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
)

// Child renders a named HTML fragment registered on the app bus.
func Child(app *core.App, ctx context.Context, name string) templ.Component {
	return templ.ComponentFunc(func(ctx context.Context, w io.Writer) error {
		reg, err := httplib.FromApp(app)
		if err != nil {
			return err
		}
		frag, ok := reg[name]
		if !ok || frag == nil {
			return nil
		}
		return frag.Render(app, ctx).Render(ctx, w)
	})
}
