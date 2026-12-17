package lib

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/lariv-in/lariv/core"
)

func serve(app *core.App) error {
	routes, ok := app.GetItem[*map[string]core.AppGetter[Route]]("routes")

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
		ctx := ContextWithApp(r.Context(), app)
		ctx = ContextWithRequestPath(ctx, r.URL.Path)
		serveMux.ServeHTTP(w, r.WithContext(ctx))
	})

	listener, err := listen(config.Network, os.ExpandEnv(config.Address))
	if err != nil {
		return err
	}
	defer listener.Close()

	if err := RunServeStartup(app); err != nil {
		return err
	}

	core.CompleteRunningPhase(app)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	return serveUntilDone(&server, listener, ctx)
}

// serveUntilDone accepts connections until ctx is cancelled or Serve returns.
// Cancelling ctx shuts the server down, which closes listener and drops a Unix socket.
func serveUntilDone(server *http.Server, listener net.Listener, ctx context.Context) error {
	errCh := make(chan error, 1)
	go func() {
		err := server.Serve(listener)
		if errors.Is(err, http.ErrServerClosed) {
			err = nil
		}
		errCh <- err
	}()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		shutdownErr := server.Shutdown(shutdownCtx)
		return errors.Join(<-errCh, shutdownErr)
	}
}
