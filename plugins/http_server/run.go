package main

import (
	"errors"
	"fmt"
	"net"
	"net/http"

	"github.com/lariv-in/lariv/core"
	"github.com/lariv-in/lariv/plugins/http_server/lib"
)

func serve(app *core.App) error {
	routes, ok := app.GetItem[*map[string]core.AppGetter[lib.Route]]("routes")

	if !ok {
		return errors.New("Routes not found in the app bus")
	}

	config, ok := app.GetItem[*Config]("config", "http_server")

	if !ok {
		return errors.New("Config not found in the app bus for http_server")
	}

	serveMux := http.NewServeMux()

	for routeName, route := range *routes {
		if route == nil {
			return fmt.Errorf("handler getter for %s is nil", routeName)
		}
		handler, err := route(app)
		if err != nil {
			return fmt.Errorf("handler for %s: %w", routeName, err)
		}
		if handler.Handler == nil {
			return fmt.Errorf("handler for %s is nil", routeName)
		}
		serveMux.Handle(handler.String(), handler.Handler)
	}

	server := http.Server{}

	server.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := lib.ContextWithApp(r.Context(), app)
		ctx = lib.ContextWithRequestPath(ctx, r.URL.Path)
		serveMux.ServeHTTP(w, r.WithContext(ctx))
	})

	listener, err := net.Listen(config.Network, config.Address)
	if err != nil {
		return err
	}

	if err := lib.RunServeStartup(app); err != nil {
		return err
	}

	return server.Serve(listener)
}
