package lib

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"sync"
	"syscall"
	"time"

	"github.com/lariv-in/lariv/core"
)

const (
	hubBusNamespace = "phase_stream"
	hubBusKey       = "hub"
	writeTimeout    = 100 * time.Millisecond
)

var stdout io.Writer = os.Stdout

// ProvideStreamPhase opens a temporary Unix domain socket, prints its path,
// and tears it down when the application exits.
type ProvideStreamPhase struct{}

// Begin creates a temp directory with socket.sock, seeds the hub's initial
// event if ("core", "total_phases") is set, stores the hub at
// ("phase_stream", "hub"), starts accepting clients and watching OS signals,
// and prints the socket path to stdout.
func (ProvideStreamPhase) Begin(app *core.App) error {
	tmpDir, err := os.MkdirTemp("", "lariv-phase-stream-*")
	if err != nil {
		return fmt.Errorf("create temp dir for phase stream socket: %w", err)
	}

	socketPath := filepath.Join(tmpDir, "socket.sock")
	ln, err := net.Listen("unix", socketPath)
	if err != nil {
		_ = os.RemoveAll(tmpDir)
		return fmt.Errorf("listen on unix socket %s: %w", socketPath, err)
	}

	hub := newStreamHub(tmpDir, socketPath, ln)
	// core.Run emitted ProvideStreamPhase's begin/running event before the hub
	// existed on the bus, so seed lastPayload manually for early subscribers.
	if total, ok := app.GetItem[int]("core", "total_phases"); ok {
		hub.broadcast(core.PhaseEvent{
			Plugin:          pluginName,
			Phase:           phaseName,
			Stage:           "begin",
			Status:          "running",
			TotalPhases:     total,
			PhasesCompleted: 0,
			PhasesRemaining: total,
		})
	}

	app.SetItem(hub, hubBusNamespace, hubBusKey)
	go hub.acceptLoop()
	hub.watchSignals()

	fmt.Fprintln(stdout, socketPath)
	return nil
}

// End closes the stream hub listener, disconnects clients, stops signal
// watching, and removes the temporary socket directory.
func (ProvideStreamPhase) End(app *core.App) error {
	hub, ok := app.GetItem[*streamHub](hubBusNamespace, hubBusKey)
	if !ok || hub == nil {
		return nil
	}
	return hub.close()
}

func streamPhaseHook(app core.App, event core.PhaseEvent) {
	hub, ok := (&app).GetItem[*streamHub](hubBusNamespace, hubBusKey)
	if !ok || hub == nil {
		return
	}
	hub.broadcast(event)
}

type streamHub struct {
	mu          sync.Mutex
	tmpDir      string
	socketPath  string
	ln          net.Listener
	clients     map[net.Conn]struct{}
	lastPayload []byte
	closed      bool
	done        chan struct{}
	stopSignals func()
}

func newStreamHub(tmpDir, socketPath string, ln net.Listener) *streamHub {
	return &streamHub{
		tmpDir:     tmpDir,
		socketPath: socketPath,
		ln:         ln,
		clients:    make(map[net.Conn]struct{}),
		done:       make(chan struct{}),
	}
}

func (h *streamHub) watchSignals() {
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)

	h.mu.Lock()
	if h.closed {
		h.mu.Unlock()
		signal.Stop(sigCh)
		return
	}
	h.stopSignals = func() {
		signal.Stop(sigCh)
	}
	h.mu.Unlock()

	go func() {
		select {
		case <-sigCh:
			_ = h.close()
		case <-h.done:
		}
	}()
}

func (h *streamHub) acceptLoop() {
	for {
		conn, err := h.ln.Accept()
		if err != nil {
			return
		}

		h.mu.Lock()
		if h.closed {
			h.mu.Unlock()
			_ = conn.Close()
			return
		}

		if len(h.lastPayload) > 0 {
			_ = conn.SetWriteDeadline(time.Now().Add(writeTimeout))
			if _, wErr := conn.Write(h.lastPayload); wErr != nil {
				h.mu.Unlock()
				_ = conn.Close()
				continue
			}
		}
		h.clients[conn] = struct{}{}
		h.mu.Unlock()
	}
}

func (h *streamHub) broadcast(event core.PhaseEvent) {
	data, err := json.Marshal(event)
	if err != nil {
		return
	}
	payload := append(data, '\n')

	h.mu.Lock()
	defer h.mu.Unlock()

	if h.closed {
		return
	}
	h.lastPayload = payload

	for conn := range h.clients {
		_ = conn.SetWriteDeadline(time.Now().Add(writeTimeout))
		if _, err := conn.Write(payload); err != nil {
			_ = conn.Close()
			delete(h.clients, conn)
		}
	}
}

func (h *streamHub) close() error {
	h.mu.Lock()
	if h.closed {
		h.mu.Unlock()
		return nil
	}
	h.closed = true
	stopSignals := h.stopSignals
	h.stopSignals = nil
	close(h.done)

	var errs []error
	if h.ln != nil {
		if err := h.ln.Close(); err != nil && !errors.Is(err, net.ErrClosed) {
			errs = append(errs, err)
		}
	}
	for conn := range h.clients {
		if err := conn.Close(); err != nil {
			errs = append(errs, err)
		}
		delete(h.clients, conn)
	}
	tmpDir := h.tmpDir
	h.mu.Unlock()

	if stopSignals != nil {
		stopSignals()
	}

	if tmpDir != "" {
		if err := os.RemoveAll(tmpDir); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}
