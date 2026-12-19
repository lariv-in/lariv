package lib

import (
	"bufio"
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/lariv-in/lariv/core"
)

type blockingPhase struct {
	entered chan struct{}
	release chan struct{}
}

func (b blockingPhase) Begin(*core.App) error {
	close(b.entered)
	<-b.release
	return nil
}

func (b blockingPhase) End(*core.App) error { return nil }

type noopPhase struct{}

func (noopPhase) Begin(*core.App) error { return nil }
func (noopPhase) End(*core.App) error   { return nil }

func TestPhaseStreamStreamsEventsAndCleansUp(t *testing.T) {
	pr, pw, err := os.Pipe()
	if err != nil {
		t.Fatalf("os.Pipe: %v", err)
	}
	origStdout := stdout
	stdout = pw
	t.Cleanup(func() {
		stdout = origStdout
		_ = pr.Close()
		_ = pw.Close()
	})

	pathCh := make(chan string, 1)
	go func() {
		scanner := bufio.NewScanner(pr)
		if scanner.Scan() {
			pathCh <- strings.TrimSpace(scanner.Text())
		}
	}()

	entered := make(chan struct{})
	release := make(chan struct{})

	dummyPlugin := core.Plugin{
		PluginMeta: core.PluginMeta{
			Name:        "dummy.plugin",
			Version:     "v0.0.1",
			Fingerprint: uuid.New(),
		},
		Register: []core.Phase{
			{
				PhaseInterface: blockingPhase{entered: entered, release: release},
				PhaseMeta: core.PhaseMeta{
					Name:        "dummy.plugin.register",
					Version:     "v0.0.1",
					Fingerprint: uuid.New(),
				},
			},
		},
		Run: []core.Phase{
			{
				PhaseInterface: noopPhase{},
				PhaseMeta: core.PhaseMeta{
					Name:        "dummy.plugin.run",
					Version:     "v0.0.1",
					Fingerprint: uuid.New(),
				},
			},
		},
	}

	runErrCh := make(chan error, 1)
	go func() {
		runErrCh <- core.Run(GetPlugin(), dummyPlugin)
	}()

	var socketPath string
	select {
	case socketPath = <-pathCh:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for socket path on stdout")
	}

	info, err := os.Stat(socketPath)
	if err != nil {
		t.Fatalf("stat socket path %s: %v", socketPath, err)
	}
	if info.Mode()&os.ModeSocket == 0 {
		t.Fatalf("expected %s to be a unix socket, got mode %v", socketPath, info.Mode())
	}

	// Wait until dummy.plugin.register has started so we can connect and observe live updates.
	select {
	case <-entered:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for blocking phase to begin")
	}

	conn, err := net.Dial("unix", socketPath)
	if err != nil {
		t.Fatalf("dial unix socket %s: %v", socketPath, err)
	}
	defer conn.Close()

	eventsCh := make(chan []core.PhaseEvent, 1)
	go func() {
		var received []core.PhaseEvent
		scanner := bufio.NewScanner(conn)
		for scanner.Scan() {
			var ev core.PhaseEvent
			if err := json.Unmarshal(scanner.Bytes(), &ev); err == nil {
				received = append(received, ev)
			}
		}
		eventsCh <- received
	}()

	// Give acceptLoop a moment to register the connection and send the snapshot before releasing.
	time.Sleep(50 * time.Millisecond)
	close(release)

	select {
	case err := <-runErrCh:
		if err != nil {
			t.Fatalf("core.Run failed: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for core.Run to finish")
	}

	var events []core.PhaseEvent
	select {
	case events = <-eventsCh:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for socket stream to close")
	}

	if len(events) < 4 {
		t.Fatalf("expected at least 4 streamed events, got %d: %+v", len(events), events)
	}

	// Verify we received the snapshot for dummy.plugin.register (begin running)
	// and subsequent completion + dummy.plugin.run + end stages.
	var sawRegisterBegin, sawRunCompleted, sawEndStage bool
	for _, ev := range events {
		if ev.TotalPhases != 3 {
			t.Fatalf("expected total_phases=3, got %d in %+v", ev.TotalPhases, ev)
		}
		if ev.PhasesCompleted+ev.PhasesRemaining != ev.TotalPhases {
			t.Fatalf("expected completed+remaining == total, got %+v", ev)
		}
		if ev.Plugin == "dummy.plugin" && ev.Phase == "dummy.plugin.register" && ev.Stage == "begin" && ev.Status == "running" {
			sawRegisterBegin = true
		}
		if ev.Plugin == "dummy.plugin" && ev.Phase == "dummy.plugin.run" && ev.Stage == "begin" && ev.Status == "completed" && ev.PhasesCompleted == 3 && ev.PhasesRemaining == 0 {
			sawRunCompleted = true
		}
		if ev.Stage == "end" {
			sawEndStage = true
		}
	}

	if !sawRegisterBegin {
		t.Fatalf("missing dummy.plugin.register begin/running event in %+v", events)
	}
	if !sawRunCompleted {
		t.Fatalf("missing dummy.plugin.run begin/completed event in %+v", events)
	}
	if !sawEndStage {
		t.Fatalf("missing end stage events in %+v", events)
	}

	// Socket and temp directory must be removed after core.Run returns.
	if _, err := os.Stat(socketPath); !os.IsNotExist(err) {
		t.Fatalf("expected socket %s to be removed, stat err = %v", socketPath, err)
	}
	if _, err := os.Stat(filepath.Dir(socketPath)); !os.IsNotExist(err) {
		t.Fatalf("expected temp dir %s to be removed, stat err = %v", filepath.Dir(socketPath), err)
	}
}

func TestPhaseStreamCleansUpOnSignal(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "lariv-phase-stream-sigtest-*")
	if err != nil {
		t.Fatalf("MkdirTemp: %v", err)
	}
	socketPath := filepath.Join(tmpDir, "socket.sock")
	ln, err := net.Listen("unix", socketPath)
	if err != nil {
		_ = os.RemoveAll(tmpDir)
		t.Fatalf("Listen: %v", err)
	}

	hub := newStreamHub(tmpDir, socketPath, ln)
	hub.watchSignals()
	t.Cleanup(func() {
		_ = hub.close()
	})

	if err := syscall.Kill(os.Getpid(), syscall.SIGTERM); err != nil {
		t.Fatalf("Kill SIGTERM: %v", err)
	}

	deadline := time.Now().Add(2 * time.Second)
	for {
		if _, err := os.Stat(tmpDir); os.IsNotExist(err) {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for signal handler to remove %s", tmpDir)
		}
		time.Sleep(10 * time.Millisecond)
	}
}
