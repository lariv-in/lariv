package lib

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"

	"github.com/a-h/templ"
	"github.com/lariv-in/lariv/core"
)

// HTMLFrag builds the templ component for one named HTML fragment.
// app is the bus the fragment was registered on. ctx is the request context.
type HTMLFrag interface {
	Render(app *core.App, ctx context.Context) templ.Component
}

// HTMLFragFunc adapts a function to [HTMLFrag].
type HTMLFragFunc func(*core.App, context.Context) templ.Component

// Render calls f. A nil function renders a nil component.
func (f HTMLFragFunc) Render(app *core.App, ctx context.Context) templ.Component {
	if f == nil {
		return nil
	}
	return f(app, ctx)
}

// HTMLFrags maps fragment names to HTML fragments.
type HTMLFrags map[string]HTMLFrag

var (
	errEmptyHTMLFragName = errors.New("html fragment name must not be empty")
	errNilHTMLFrag       = errors.New("html fragment must not be nil")
	errHTMLFragsMissing  = errors.New("html_frags not found in the app bus; is lariv.http_server installed?")
	errAppMissing        = errors.New("app missing from request context")
)

type appContextKey struct{}
type requestPathContextKey struct{}

// ContextWithApp returns a child context carrying app.
func ContextWithApp(ctx context.Context, app *core.App) context.Context {
	return context.WithValue(ctx, appContextKey{}, app)
}

// AppFromContext returns the app stored by [ContextWithApp].
func AppFromContext(ctx context.Context) (*core.App, bool) {
	app, ok := ctx.Value(appContextKey{}).(*core.App)
	return app, ok && app != nil
}

// ContextWithRequestPath returns a child context carrying the request URL path.
func ContextWithRequestPath(ctx context.Context, reqPath string) context.Context {
	return context.WithValue(ctx, requestPathContextKey{}, reqPath)
}

// RequestPathFromContext returns the request path stored by [ContextWithRequestPath].
func RequestPathFromContext(ctx context.Context) (string, bool) {
	reqPath, ok := ctx.Value(requestPathContextKey{}).(string)
	return reqPath, ok && reqPath != ""
}

// Register stores frag on the app bus under name.
// It rejects an empty name, a nil fragment, a missing registry, and a duplicate name.
func Register(app *core.App, name string, frag HTMLFrag) error {
	if name == "" {
		return errEmptyHTMLFragName
	}
	if frag == nil {
		return errNilHTMLFrag
	}

	reg, ok := app.GetItem[*map[string]HTMLFrag]("html_frags")
	if !ok {
		return errHTMLFragsMissing
	}
	if _, exists := (*reg)[name]; exists {
		return fmt.Errorf("html fragment %q is already registered", name)
	}

	(*reg)[name] = frag
	return nil
}

// FromApp returns the HTML fragment registry from the app bus.
func FromApp(app *core.App) (HTMLFrags, error) {
	reg, ok := app.GetItem[*map[string]HTMLFrag]("html_frags")
	if !ok {
		return nil, errHTMLFragsMissing
	}
	return *reg, nil
}

// HTMLFragHandler returns an HTTP handler for the HTML fragment registered as name.
// The request context must carry the app via [ContextWithApp].
// The handler loads that fragment, renders it to HTML, and writes the document.
func HTMLFragHandler(name string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		component, err := componentFor(name, r.Context())
		if err != nil {
			log.Printf("http_server: html fragment %q: %v", name, err)
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}

		var buf bytes.Buffer
		if err := component.Render(r.Context(), &buf); err != nil {
			log.Printf("http_server: html fragment %q: %v", name, err)
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(buf.Bytes())
	})
}

func componentFor(name string, ctx context.Context) (templ.Component, error) {
	app, ok := AppFromContext(ctx)
	if !ok {
		return nil, errAppMissing
	}
	reg, err := FromApp(app)
	if err != nil {
		return nil, err
	}
	frag, ok := reg[name]
	if !ok || frag == nil {
		return nil, fmt.Errorf("html fragment %q is not registered", name)
	}
	component := frag.Render(app, ctx)
	if component == nil {
		return nil, fmt.Errorf("html fragment %q rendered a nil component", name)
	}
	return component, nil
}
