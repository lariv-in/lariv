package main

import (
	"errors"
	"net/http"

	"github.com/lariv-in/lariv/core"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

type RegisterWebComponentsRoutePhase struct{}

func (RegisterWebComponentsRoutePhase) Begin(app *core.App) error {
	routes, ok := app.GetItem[*map[httplib.Route]core.AppGetter[http.Handler]]("routes")
	if !ok {
		return errors.New("routes not found in the app bus; is lariv.http_server installed?")
	}

	(*routes)[httplib.Route{Method: http.MethodGet, Path: "/web-components/{name}"}] = func(a *core.App) (http.Handler, error) {
		reg, err := webcomponents.FromApp(a)
		if err != nil {
			return nil, err
		}
		return webcomponents.Handler(reg), nil
	}
	return nil
}

func (RegisterWebComponentsRoutePhase) End(app *core.App) error {
	return nil
}
