package fragments

import (
	"context"
	"io"

	"github.com/a-h/templ"
	"github.com/lariv-in/lariv/core"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
)

// Child renders another plugin's registered HTML fragment by name, or nothing
// when that fragment is not registered.
func Child(app *core.App, ctx context.Context, name string) templ.Component {
	return templ.ComponentFunc(func(renderCtx context.Context, w io.Writer) error {
		if app == nil {
			return nil
		}
		reg, err := httplib.FromApp(app)
		if err != nil {
			return nil
		}
		frag, ok := reg[name]
		if !ok || frag == nil {
			return nil
		}
		c := frag.Render(app, ctx)
		if c == nil {
			return nil
		}
		return c.Render(renderCtx, w)
	})
}

// Fail returns an error component for unrendered template errors.
func Fail(err error) templ.Component {
	return ErrorPage("Template error", err.Error())
}
