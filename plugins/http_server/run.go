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
	routes, ok := app.GetItem[*map[lib.Route]core.AppGetter[http.Handler]]("routes")

	if !ok {
		return errors.New("Routes not found in the app bus")
	}

	config, ok := app.GetItem[*Config]("config", "http_server")

	if !ok {
		return errors.New("Config not found in the app bus for http_server")
	}

	serveMux := http.NewServeMux()

	for route, getHandler := range *routes {
		if getHandler == nil {
			return fmt.Errorf("handler getter for %s is nil", route.String())
		}
		handler, err := getHandler(app)
		if err != nil {
			return fmt.Errorf("handler for %s: %w", route.String(), err)
		}
		if handler == nil {
			return fmt.Errorf("handler for %s is nil", route.String())
		}
		serveMux.Handle(route.String(), handler)
	}

	server := http.Server{}

	server.Handler = serveMux

	listener, err := net.Listen(config.Network, config.Address)
	if err != nil {
		return err
	}

	return server.Serve(listener)
}
