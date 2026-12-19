package lib

import (
	"bufio"
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/lariv-in/lariv/core"
)

var (
	errBadSignatureSize = errors.New("invalid signature length")
	errBadSignature     = errors.New("signature does not match binary")
)

// maxBinaryBytes is the largest replacement binary accepted in one request.
const maxBinaryBytes = 512 << 20

const maxStderrBytes = 16 << 10

var socketWaitTimeout = 15 * time.Second

// verifySignature reports whether sig is a valid Ed25519 signature of binary.
func verifySignature(pub ed25519.PublicKey, binary, sig []byte) error {
	if len(sig) != ed25519.SignatureSize {
		return errBadSignatureSize
	}
	if !ed25519.Verify(pub, binary, sig) {
		return errBadSignature
	}
	return nil
}

// replaceExecutable atomically overwrites the file at targetPath with data.
// Linux refuses to open a running executable for write (ETXTBSY), so the new
// bytes are written beside targetPath and renamed onto that path.
func replaceExecutable(targetPath string, data []byte) error {
	dir := filepath.Dir(targetPath)
	base := filepath.Base(targetPath)
	f, err := os.CreateTemp(dir, base+".new.*")
	if err != nil {
		return fmt.Errorf("create staging binary: %w", err)
	}
	staging := f.Name()

	_, writeErr := f.Write(data)
	closeErr := f.Close()
	if writeErr != nil {
		os.Remove(staging)
		return fmt.Errorf("write staging binary: %w", writeErr)
	}
	if closeErr != nil {
		os.Remove(staging)
		return fmt.Errorf("close staging binary: %w", closeErr)
	}
	if err := os.Chmod(staging, 0o755); err != nil {
		os.Remove(staging)
		return fmt.Errorf("chmod staging binary: %w", err)
	}
	if err := os.Rename(staging, targetPath); err != nil {
		os.Remove(staging)
		return fmt.Errorf("replace binary: %w", err)
	}
	return nil
}

// defaultDeploy runs dep.StopCommand, starts dep.StartCommand, connects to the
// phase_stream Unix socket printed on its stdout, and streams PhaseEvent NDJSON
// lines to w. Pre-stream failures return an error; mid-stream failures are
// written as an {"error": ...} JSON line on the stream.
func defaultDeploy(ctx context.Context, w http.ResponseWriter, dep DeploymentConfig) error {
	if err := runStopCommand(ctx, dep); err != nil {
		return fmt.Errorf("stop existing process: %w", err)
	}

	proc, err := startAndWatchCommand(dep)
	if err != nil {
		return err
	}

	sockPath, err := waitForSocketPath(ctx, proc.linesCh, proc.waitCh, proc.stderrBuf)
	if err != nil {
		return err
	}

	dialer := net.Dialer{Timeout: 5 * time.Second}
	conn, err := dialer.DialContext(ctx, "unix", sockPath)
	if err != nil {
		return fmt.Errorf("connect to phase stream socket %s: %w", sockPath, err)
	}
	defer conn.Close()

	streamSocketStatus(ctx, w, conn, proc.waitCh, proc.stderrBuf)
	return nil
}

func runStopCommand(ctx context.Context, dep DeploymentConfig) error {
	cmd := exec.CommandContext(ctx, "sh", "-c", dep.StopCommand)
	cmd.Dir = dep.Cwd
	out, err := cmd.CombinedOutput()
	if err != nil {
		if trimmed := strings.TrimSpace(string(out)); trimmed != "" {
			return fmt.Errorf("%w (output: %s)", err, trimmed)
		}
		return err
	}
	return nil
}

type startedProcess struct {
	linesCh   <-chan string
	waitCh    <-chan error
	stderrBuf *boundedBuffer
}

func startAndWatchCommand(dep DeploymentConfig) (*startedProcess, error) {
	cmd := exec.Command("sh", "-c", dep.StartCommand)
	startDir := dep.StartCwd
	if strings.TrimSpace(startDir) == "" {
		startDir = dep.Cwd
	}
	cmd.Dir = startDir
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, fmt.Errorf("open stdout pipe: %w", err)
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return nil, fmt.Errorf("open stderr pipe: %w", err)
	}

	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("start command %q: %w", dep.StartCommand, err)
	}

	stderrBuf := &boundedBuffer{limit: maxStderrBytes}
	linesCh := make(chan string, 16)
	var pipesWG sync.WaitGroup
	pipesWG.Add(2)

	// Drain stdout continuously so the child never blocks on pipe writes after startup.
	go func() {
		defer pipesWG.Done()
		defer close(linesCh)
		scanner := bufio.NewScanner(stdout)
		scanner.Buffer(make([]byte, 0, 4096), 64*1024)
		for scanner.Scan() {
			line := scanner.Text()
			select {
			case linesCh <- line:
			default:
				// Stop queuing once the consumer is no longer reading, but keep draining.
			}
		}
	}()

	go func() {
		defer pipesWG.Done()
		_, _ = io.Copy(stderrBuf, stderr)
	}()

	waitCh := make(chan error, 1)
	go func() {
		pipesWG.Wait()
		waitCh <- cmd.Wait()
		close(waitCh)
	}()

	return &startedProcess{
		linesCh:   linesCh,
		waitCh:    waitCh,
		stderrBuf: stderrBuf,
	}, nil
}

// startAllDeployments starts the configured start_command for every deployment
// in deterministic name order.
func startAllDeployments(deployments map[string]DeploymentConfig) error {
	names := make([]string, 0, len(deployments))
	for name := range deployments {
		names = append(names, name)
	}
	sort.Strings(names)

	for _, name := range names {
		dep := deployments[name]
		log.Printf("lariv_updater: starting deployment %s", name)
		if _, err := startAndWatchCommand(dep); err != nil {
			return fmt.Errorf("deployment %q: %w", name, err)
		}
	}
	return nil
}

func waitForSocketPath(ctx context.Context, linesCh <-chan string, waitCh <-chan error, stderrBuf *boundedBuffer) (string, error) {
	timer := time.NewTimer(socketWaitTimeout)
	defer timer.Stop()

	for {
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-timer.C:
			return "", formatProcessError("timed out waiting for phase stream socket path", nil, stderrBuf)
		case err, ok := <-waitCh:
			if !ok {
				err = nil
			}
			return "", formatProcessError("process exited before emitting phase stream socket path", err, stderrBuf)
		case line, ok := <-linesCh:
			if !ok {
				var waitErr error
				select {
				case waitErr = <-waitCh:
				case <-time.After(1 * time.Second):
				}
				return "", formatProcessError("stdout closed before emitting phase stream socket path", waitErr, stderrBuf)
			}
			if isSocketPathLine(line) {
				return strings.TrimSpace(line), nil
			}
		}
	}
}

func isSocketPathLine(line string) bool {
	trimmed := strings.TrimSpace(line)
	return trimmed != "" && filepath.Ext(trimmed) == ".sock" && !strings.ContainsAny(trimmed, " \t")
}

type connLine struct {
	data []byte
	err  error
}

func streamSocketStatus(ctx context.Context, w http.ResponseWriter, conn net.Conn, waitCh <-chan error, stderrBuf *boundedBuffer) {
	w.Header().Set("Content-Type", "application/x-ndjson; charset=utf-8")
	w.WriteHeader(http.StatusOK)

	rc := http.NewResponseController(w)
	_ = rc.Flush()

	connLines := make(chan connLine, 16)
	go func() {
		defer close(connLines)
		scanner := bufio.NewScanner(conn)
		scanner.Buffer(make([]byte, 0, 4096), 1024*1024)
		for scanner.Scan() {
			line := append([]byte(nil), scanner.Bytes()...)
			connLines <- connLine{data: line}
		}
		if err := scanner.Err(); err != nil {
			connLines <- connLine{err: err}
			return
		}
		connLines <- connLine{err: io.EOF}
	}()

	writeError := func(msg string) {
		payload, err := json.Marshal(struct {
			Error string `json:"error"`
		}{Error: msg})
		if err != nil {
			return
		}
		_, _ = w.Write(append(payload, '\n'))
		_ = rc.Flush()
	}

	for {
		select {
		case <-ctx.Done():
			return
		case err, ok := <-waitCh:
			if !ok {
				err = nil
			}
			writeError(formatProcessError("process exited during startup", err, stderrBuf).Error())
			return
		case item, ok := <-connLines:
			if !ok || item.err != nil {
				var waitErr error
				select {
				case waitErr = <-waitCh:
				default:
				}
				if waitErr != nil {
					writeError(formatProcessError("phase stream closed unexpectedly", waitErr, stderrBuf).Error())
				} else if item.err != nil && !errors.Is(item.err, io.EOF) {
					writeError(fmt.Sprintf("phase stream read error: %v", item.err))
				} else {
					writeError("phase stream closed before startup completed")
				}
				return
			}

			_, _ = w.Write(append(item.data, '\n'))
			_ = rc.Flush()

			var ev core.PhaseEvent
			if err := json.Unmarshal(item.data, &ev); err != nil {
				continue
			}
			if ev.PhasesRemaining == 0 && ev.Status == "completed" {
				return
			}
			if ev.Status == "failed" {
				writeError(fmt.Sprintf("phase %q (%s) failed", ev.Phase, ev.Plugin))
				return
			}
		}
	}
}

func formatProcessError(prefix string, err error, stderrBuf *boundedBuffer) error {
	msg := prefix
	if err != nil {
		msg = fmt.Sprintf("%s: %v", msg, err)
	}
	if stderr := strings.TrimSpace(stderrBuf.String()); stderr != "" {
		msg = fmt.Sprintf("%s (stderr: %s)", msg, stderr)
	}
	return errors.New(msg)
}

type boundedBuffer struct {
	mu    sync.Mutex
	buf   bytes.Buffer
	limit int
}

func (b *boundedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()

	if b.limit <= 0 {
		return len(p), nil
	}
	if len(p) >= b.limit {
		b.buf.Reset()
		b.buf.Write(p[len(p)-b.limit:])
		return len(p), nil
	}
	if b.buf.Len()+len(p) > b.limit {
		excess := b.buf.Len() + len(p) - b.limit
		b.buf.Next(excess)
	}
	b.buf.Write(p)
	return len(p), nil
}

func (b *boundedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func readLimited(r io.Reader, limit int64) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("payload exceeds %d bytes", limit)
	}
	return data, nil
}
