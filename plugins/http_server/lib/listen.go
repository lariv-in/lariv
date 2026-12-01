package lib

import (
	"errors"
	"fmt"
	"net"
	"os"
	"sync"
)

// listen binds network/address. A filesystem Unix socket left at address is
// removed first so a restarted process can bind that path again. The new
// socket keeps the previous socket's permission bits.
func listen(network, address string) (net.Listener, error) {
	socketPath, unixSocket := unixSocketPath(network, address)
	var perm os.FileMode
	var keepPerm bool
	if unixSocket {
		var err error
		perm, keepPerm, err = removeUnixSocket(socketPath)
		if err != nil {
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
	if keepPerm {
		if err := os.Chmod(socketPath, perm); err != nil {
			ln.Close()
			return nil, fmt.Errorf("apply socket permissions: %w", err)
		}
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

// removeUnixSocket deletes a leftover socket at path.
// The returned mode is that socket's permission bits when one was removed.
func removeUnixSocket(path string) (os.FileMode, bool, error) {
	fi, err := os.Lstat(path)
	if err != nil {
		if os.IsNotExist(err) {
			return 0, false, nil
		}
		return 0, false, err
	}
	if fi.Mode()&os.ModeSocket == 0 {
		return 0, false, fmt.Errorf("listen address %s exists and is not a socket", path)
	}
	perm := fi.Mode().Perm()
	if err := os.Remove(path); err != nil {
		return 0, false, err
	}
	return perm, true, nil
}
