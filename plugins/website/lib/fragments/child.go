package fragments

import (
	"context"
	"io"

	"github.com/a-h/templ"
	"github.com/lariv-in/lariv/core"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
)

// Child renders a named HTML fragment registered by another plugin on html_frags.
// When the fragment is not registered (e.g. minimal unit tests), it renders nothing.
func Child(app *core.App, ctx context.Context, name string) templ.Component {
	reg, err := httplib.FromApp(app)
	if err != nil {
		return Fail(nil)
	}
	frag, ok := reg[name]
	if !ok || frag == nil {
		return Fail(nil)
	}
	component := frag.Render(app, ctx)
	if component == nil {
		return Fail(nil)
	}
	return component
}

// Fail renders err when the component is written.
func Fail(err error) templ.Component {
	return templ.ComponentFunc(func(context.Context, io.Writer) error {
		return err
	})
}
