package main

import (
	"github.com/lariv-in/lariv/core"
)

type Config struct {
	Network string // The network must be "tcp", "tcp4", "tcp6", "unix" or "unixpacket", goes straight to net.Listen
	Address string // The network address, goes straight to net.Listen
}

type RegisterConfigPhase struct{}

func (RegisterConfigPhase) Begin(app *core.App) error {
	app.SetItem(&Config{}, "config", "http_server")
	return nil
}

func (RegisterConfigPhase) End(app *core.App) error {
	return nil
}
