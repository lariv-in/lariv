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
	routes, ok := app.GetItem[*map[string]core.AppGetter[httplib.Route]]("routes")
	if !ok {
		return errors.New("routes not found in the app bus; is lariv.http_server installed?")
	}

	if err := registerRoute(routes, http.MethodGet, "/web-components/{name}", func(a *core.App) (http.Handler, error) {
		reg, err := webcomponents.FromApp(a)
		if err != nil {
			return nil, err
		}
		return webcomponents.Handler(reg), nil
	}); err != nil {
		return err
	}
	return registerRoute(routes, http.MethodGet, "/web-components/icons/{name}", func(*core.App) (http.Handler, error) {
		return webcomponents.IconHandler(), nil
	})
}

func registerRoute(routes *map[string]core.AppGetter[httplib.Route], method, path string, handler func(*core.App) (http.Handler, error)) error {
	route := httplib.Route{Method: method, Path: path}
	name := route.String()
	if _, exists := (*routes)[name]; exists {
		return errors.New("route " + name + " is already registered")
	}
	(*routes)[name] = func(a *core.App) (httplib.Route, error) {
		resolved, err := handler(a)
		if err != nil {
			return httplib.Route{}, err
		}
		route.Handler = resolved
		return route, nil
	}
	return nil
}

func (RegisterWebComponentsRoutePhase) End(app *core.App) error {
	return nil
}
