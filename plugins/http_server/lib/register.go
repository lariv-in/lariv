package lib

import (
	"github.com/lariv-in/lariv/core"
)

// Config holds the listener settings read from config.http_server when `serve` runs.
type Config struct {
	Network string // The network must be "tcp", "tcp4", "tcp6", "unix" or "unixpacket", goes straight to net.Listen
	Address string // The network address, goes straight to net.Listen (expanded via os.ExpandEnv)
}

// RegisterConfigPhase registers an empty *Config under config.http_server.
type RegisterConfigPhase struct{}

// Begin stores &Config{} at ("config", "http_server").
func (RegisterConfigPhase) Begin(app *core.App) error {
	app.SetItem(&Config{}, "config", "http_server")
	return nil
}

// End is a no-op.
func (RegisterConfigPhase) End(app *core.App) error {
	return nil
}
