package lib

import (
	"errors"
	"fmt"
	"net"
	"os"
	"sync"
)

// listen binds network/address. A filesystem Unix socket left at address is
// removed first so a restarted process can bind that path again.
func listen(network, address string) (net.Listener, error) {
	socketPath, unixSocket := unixSocketPath(network, address)
	if unixSocket {
		if err := removeUnixSocket(socketPath); err != nil {
			return nil, err
		}
	}
	ln, err := net.Listen(network, address)
	if err != nil {
		return nil, err
	}
	if ul, ok := ln.(*net.UnixListener); ok {
		ul.SetUnlinkOnClose(true)
	}
	if !unixSocket {
		return ln, nil
	}
	return &socketListener{Listener: ln, socketPath: socketPath}, nil
}

// socketListener removes its filesystem socket when the listener closes.
type socketListener struct {
	net.Listener
	socketPath string

	once sync.Once
	err  error
}

func (l *socketListener) Close() error {
	l.once.Do(func() {
		l.err = l.Listener.Close()
		if rmErr := os.Remove(l.socketPath); rmErr != nil && !os.IsNotExist(rmErr) {
			l.err = errors.Join(l.err, rmErr)
		}
	})
	return l.err
}

func unixSocketPath(network, address string) (string, bool) {
	if network != "unix" && network != "unixpacket" {
		return "", false
	}
	if address == "" || address[0] == '@' || address[0] == 0 {
		return "", false
	}
	return address, true
}

func removeUnixSocket(path string) error {
	fi, err := os.Lstat(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	if fi.Mode()&os.ModeSocket == 0 {
		return fmt.Errorf("listen address %s exists and is not a socket", path)
	}
	return os.Remove(path)
}
