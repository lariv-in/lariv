package fragments

import (
	"context"
	"fmt"
	"io"

	"github.com/a-h/templ"
	"github.com/lariv-in/lariv/core"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
)

// Child renders the HTML fragment registered as name on app.
func Child(app *core.App, ctx context.Context, name string) templ.Component {
	reg, err := httplib.FromApp(app)
	if err != nil {
		return Fail(err)
	}
	frag, ok := reg[name]
	if !ok || frag == nil {
		return Fail(fmt.Errorf("html fragment %q is not registered", name))
	}
	component := frag.Render(app, ctx)
	if component == nil {
		return Fail(fmt.Errorf("html fragment %q rendered a nil component", name))
	}
	return component
}

// Fail renders err when the component is written.
func Fail(err error) templ.Component {
	return templ.ComponentFunc(func(context.Context, io.Writer) error {
		return err
	})
}

func unknownTag(tag string) templ.Component {
	return Fail(fmt.Errorf("unknown element %q", tag))
}
