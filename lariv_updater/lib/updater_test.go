package lib

import (
	"bufio"
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"io"
	"log"
	"mime/multipart"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/lariv-in/lariv/core"
)

func TestParsePublicKey(t *testing.T) {
	pub, _, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	encoded := base64.StdEncoding.EncodeToString(pub)
	got, err := parsePublicKey(encoded)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, pub) {
		t.Fatalf("decoded key = %x, want %x", got, pub)
	}

	if _, err := parsePublicKey(""); err == nil {
		t.Fatal("empty key accepted")
	}
	if _, err := parsePublicKey("not base64!!!"); err == nil {
		t.Fatal("invalid base64 accepted")
	}
	short := base64.StdEncoding.EncodeToString([]byte("too-short"))
	if _, err := parsePublicKey(short); err == nil {
		t.Fatal("short key accepted")
	}

	der, err := x509.MarshalPKIXPublicKey(pub)
	if err != nil {
		t.Fatal(err)
	}
	fromDER, err := parsePublicKey(base64.StdEncoding.EncodeToString(der))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(fromDER, pub) {
		t.Fatalf("DER key = %x, want %x", fromDER, pub)
	}
	block := pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der})
	fromPEM, err := parsePublicKey(string(block))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(fromPEM, pub) {
		t.Fatalf("PEM key = %x, want %x", fromPEM, pub)
	}

	ec, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	ecDER, err := x509.MarshalPKIXPublicKey(&ec.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := parsePublicKey(base64.StdEncoding.EncodeToString(ecDER)); err == nil {
		t.Fatal("non-Ed25519 key accepted")
	}
}

func TestValidateConfig(t *testing.T) {
	pub, _, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	pubB64 := base64.StdEncoding.EncodeToString(pub)

	deps, err := validateConfig(&Config{Deployments: map[string]DeploymentConfig{
		"app1": {BinaryPath: "/opt/app1/bin", StartCommand: "/opt/app1/bin serve", StopCommand: "systemctl stop app1", PublicKey: pubB64},
		"app2": {BinaryPath: "/opt/app2/bin", StartCommand: "/opt/app2/bin run", StartCwd: "/srv/app2/start", StopCommand: "pkill app2", Cwd: "/srv/app2", PublicKey: pubB64},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(deps["app1"].parsedKey, pub) {
		t.Fatal("parsedKey mismatch")
	}
	if deps["app1"].Cwd != "/opt/app1" {
		t.Fatalf("default Cwd = %q, want /opt/app1", deps["app1"].Cwd)
	}
	if deps["app1"].StartCwd != "/opt/app1" {
		t.Fatalf("default StartCwd = %q, want /opt/app1", deps["app1"].StartCwd)
	}
	if deps["app2"].Cwd != "/srv/app2" || deps["app2"].StartCwd != "/srv/app2/start" || deps["app2"].StartCommand != "/opt/app2/bin run" || deps["app2"].StopCommand != "pkill app2" {
		t.Fatalf("app2 config = %+v", deps["app2"])
	}

	bad := map[string]*Config{
		"nil":                   nil,
		"empty deployments":     {},
		"missing binary_path":   {Deployments: map[string]DeploymentConfig{"a": {StartCommand: "start", StopCommand: "stop", PublicKey: pubB64}}},
		"missing start_command": {Deployments: map[string]DeploymentConfig{"a": {BinaryPath: "/b", StopCommand: "stop", PublicKey: pubB64}}},
		"missing stop_command":  {Deployments: map[string]DeploymentConfig{"a": {BinaryPath: "/b", StartCommand: "start", PublicKey: pubB64}}},
		"invalid public_key":    {Deployments: map[string]DeploymentConfig{"a": {BinaryPath: "/b", StartCommand: "start", StopCommand: "stop", PublicKey: "bad"}}},
	}
	for name, cfg := range bad {
		if _, err := validateConfig(cfg); err == nil {
			t.Fatalf("%s: expected error", name)
		}
	}
}

func TestVerifySignature(t *testing.T) {
	pub, priv, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	binary := []byte("replacement-binary")
	sig := ed25519.Sign(priv, binary)

	if err := verifySignature(pub, binary, sig); err != nil {
		t.Fatal(err)
	}
	if err := verifySignature(pub, binary, sig[:len(sig)-1]); !errors.Is(err, errBadSignatureSize) {
		t.Fatalf("short signature: got %v", err)
	}
	sig[0] ^= 0xff
	if err := verifySignature(pub, binary, sig); !errors.Is(err, errBadSignature) {
		t.Fatalf("tampered signature: got %v", err)
	}
	other, _, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	good := ed25519.Sign(priv, binary)
	if err := verifySignature(other, binary, good); !errors.Is(err, errBadSignature) {
		t.Fatalf("wrong key: got %v", err)
	}
}

func TestReplaceExecutable(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, "lariv")
	if err := os.WriteFile(exe, []byte("old"), 0o755); err != nil {
		t.Fatal(err)
	}

	next := []byte("new-binary-bytes")
	if err := replaceExecutable(exe, next); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(exe)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, next) {
		t.Fatalf("exe contents = %q", got)
	}
	info, err := os.Stat(exe)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o755 {
		t.Fatalf("mode = %o, want 755", info.Mode().Perm())
	}
}

func newTestDeployments(t *testing.T) (deps map[string]DeploymentConfig, priv1 ed25519.PrivateKey, bin1, bin2 string) {
	t.Helper()
	pub1, priv1, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	pub2, _, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	bin1 = filepath.Join(dir, "app1")
	bin2 = filepath.Join(dir, "app2")
	for _, p := range []string{bin1, bin2} {
		if err := os.WriteFile(p, []byte("old"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	deps, err = validateConfig(&Config{Deployments: map[string]DeploymentConfig{
		"app1": {BinaryPath: bin1, StartCommand: bin1, StopCommand: "true", PublicKey: base64.StdEncoding.EncodeToString(pub1)},
		"app2": {BinaryPath: bin2, StartCommand: bin2, StopCommand: "true", PublicKey: base64.StdEncoding.EncodeToString(pub2)},
	}})
	if err != nil {
		t.Fatal(err)
	}
	return deps, priv1, bin1, bin2
}

func stubDeploy(t *testing.T, fn func(ctx context.Context, w http.ResponseWriter, dep DeploymentConfig) error) {
	t.Helper()
	orig := deployFn
	t.Cleanup(func() { deployFn = orig })
	deployFn = fn
}

func TestUpdateHandler(t *testing.T) {
	deps, priv1, bin1, bin2 := newTestDeployments(t)
	handler := updateHandler(deps)
	binary := []byte("new-app1-binary")
	sig := ed25519.Sign(priv1, binary)

	var deployed []string
	stubDeploy(t, func(_ context.Context, w http.ResponseWriter, dep DeploymentConfig) error {
		deployed = append(deployed, dep.BinaryPath)
		data, _ := os.ReadFile(bin1)
		if string(data) != string(binary) {
			t.Errorf("binary not written before deploy: %q", data)
		}
		w.Header().Set("Content-Type", "application/x-ndjson; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("{\"status\":\"completed\"}\n"))
		return nil
	})

	rec := postUpdate(t, handler, "app1", binary, sig)
	if rec.Code != http.StatusOK || rec.Body.String() != "{\"status\":\"completed\"}\n" {
		t.Fatalf("status = %d, body = %q", rec.Code, rec.Body)
	}
	if len(deployed) != 1 || deployed[0] != bin1 {
		t.Fatalf("deployed = %v", deployed)
	}

	deployed = nil
	for name, rec := range map[string]*httptest.ResponseRecorder{
		"tampered binary": postUpdate(t, handler, "app1", []byte("tampered"), sig),
		"wrong key":       postUpdate(t, handler, "app2", binary, sig),
		"short signature": postUpdate(t, handler, "app1", binary, sig[:10]),
		"no deployment":   postUpdate(t, handler, "", binary, sig),
		"no multipart":    postRaw(handler),
	} {
		if rec.Code != http.StatusBadRequest || !strings.HasPrefix(rec.Body.String(), "Invalid payload") {
			t.Errorf("%s: status = %d, body = %q", name, rec.Code, rec.Body)
		}
	}
	if len(deployed) != 0 {
		t.Fatalf("deploy ran on invalid payload: %v", deployed)
	}
	if got, _ := os.ReadFile(bin2); string(got) != "old" {
		t.Fatalf("app2 binary modified: %q", got)
	}

	if rec := postUpdate(t, handler, "nope", binary, sig); rec.Code != http.StatusNotFound {
		t.Fatalf("unknown deployment status = %d", rec.Code)
	}
}

func TestUpdateHandlerDeployFailure(t *testing.T) {
	deps, priv1, _, _ := newTestDeployments(t)
	stubDeploy(t, func(context.Context, http.ResponseWriter, DeploymentConfig) error {
		return errors.New("exit status 3")
	})
	binary := []byte("bin")
	rec := postUpdate(t, updateHandler(deps), "app1", binary, ed25519.Sign(priv1, binary))
	if rec.Code != http.StatusInternalServerError || !strings.Contains(rec.Body.String(), "exit status 3") {
		t.Fatalf("status = %d, body = %q", rec.Code, rec.Body)
	}
}

func TestUpdateHandlerWriteFailure(t *testing.T) {
	_, priv, _, _ := newTestDeployments(t)
	pub := priv.Public().(ed25519.PublicKey)
	deps, err := validateConfig(&Config{Deployments: map[string]DeploymentConfig{
		"x": {BinaryPath: "/nonexistent-dir/bin", StartCommand: "start", StopCommand: "stop", PublicKey: base64.StdEncoding.EncodeToString(pub)},
	}})
	if err != nil {
		t.Fatal(err)
	}
	stubDeploy(t, func(context.Context, http.ResponseWriter, DeploymentConfig) error {
		t.Error("deploy ran after write failure")
		return nil
	})
	binary := []byte("bin")
	rec := postUpdate(t, updateHandler(deps), "x", binary, ed25519.Sign(priv, binary))
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, body = %q", rec.Code, rec.Body)
	}
}

func TestRunStopCommand(t *testing.T) {
	dir := t.TempDir()
	marker := filepath.Join(dir, "stopped.txt")

	dep := DeploymentConfig{
		Cwd:         dir,
		StopCommand: "pwd > " + marker,
	}
	if err := runStopCommand(context.Background(), dep); err != nil {
		t.Fatalf("runStopCommand failed: %v", err)
	}
	got, err := os.ReadFile(marker)
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(string(got)) != dir {
		t.Fatalf("stop command cwd = %q, want %q", strings.TrimSpace(string(got)), dir)
	}

	failDep := DeploymentConfig{
		Cwd:         dir,
		StopCommand: "echo stop-boom >&2; exit 4",
	}
	err = runStopCommand(context.Background(), failDep)
	if err == nil || !strings.Contains(err.Error(), "stop-boom") {
		t.Fatalf("expected error containing stop-boom, got %v", err)
	}
}

func TestStartAndWatchCommandUsesStartCwd(t *testing.T) {
	cwdDir := t.TempDir()
	startDir := t.TempDir()
	marker := filepath.Join(cwdDir, "started_pwd.txt")

	proc, err := startAndWatchCommand(DeploymentConfig{
		Cwd:          cwdDir,
		StartCwd:     startDir,
		StartCommand: "pwd > " + marker,
	})
	if err != nil {
		t.Fatalf("startAndWatchCommand failed: %v", err)
	}
	if err := <-proc.waitCh; err != nil {
		t.Fatalf("start command exited with error: %v", err)
	}
	got, err := os.ReadFile(marker)
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(string(got)) != startDir {
		t.Fatalf("start command cwd = %q, want %q", strings.TrimSpace(string(got)), startDir)
	}
}

func TestStartAllDeployments(t *testing.T) {
	dir := t.TempDir()
	orderFile := filepath.Join(dir, "order.txt")
	deployments := map[string]DeploymentConfig{
		"beta":  {Cwd: dir, StartCommand: "echo beta >> " + orderFile},
		"alpha": {Cwd: dir, StartCommand: "echo alpha >> " + orderFile},
	}

	if err := startAllDeployments(deployments); err != nil {
		t.Fatalf("startAllDeployments failed: %v", err)
	}

	deadline := time.Now().Add(2 * time.Second)
	for {
		data, err := os.ReadFile(orderFile)
		if err == nil {
			lines := strings.Fields(string(data))
			if len(lines) == 2 {
				break
			}
		}
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for start commands to write %s", orderFile)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func waitForProcessExit(pid int, timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for {
		err := syscall.Kill(pid, 0)
		if errors.Is(err, syscall.ESRCH) {
			return true
		}
		if time.Now().After(deadline) {
			return false
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func TestRealDeployStreamsPhaseEvents(t *testing.T) {
	helperBytes := buildTestServiceBinary(t)

	dir := t.TempDir()
	binPath := filepath.Join(dir, "service")
	pidPath := filepath.Join(dir, "service.pid")
	cwdPath := filepath.Join(dir, "workdir")
	if err := os.MkdirAll(cwdPath, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(binPath, []byte("placeholder"), 0o755); err != nil {
		t.Fatal(err)
	}

	pub, priv, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		if data, err := os.ReadFile(pidPath); err == nil {
			if pid, err := strconv.Atoi(strings.TrimSpace(string(data))); err == nil && pid > 0 {
				_ = syscall.Kill(pid, syscall.SIGKILL)
			}
		}
	})

	stopCmd := "if [ -f " + pidPath + " ]; then kill $(cat " + pidPath + ") 2>/dev/null || true; fi"
	deps, err := validateConfig(&Config{Deployments: map[string]DeploymentConfig{
		"svc": {
			BinaryPath:   binPath,
			StartCommand: "exec " + binPath + " ok " + pidPath,
			StopCommand:  stopCmd,
			Cwd:          cwdPath,
			PublicKey:    base64.StdEncoding.EncodeToString(pub),
		},
	}})
	if err != nil {
		t.Fatal(err)
	}

	srv := httptest.NewServer(updateHandler(deps))
	t.Cleanup(srv.Close)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	// 1. Initial deployment: streams PhaseEvents and leaves child running.
	sig := ed25519.Sign(priv, helperBytes)
	resp := postUpdateServer(t, ctx, srv.URL, "svc", helperBytes, sig)
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("deploy 1 status = %d, body = %q", resp.StatusCode, body)
	}

	events := parseNDJSONEvents(t, body)
	if len(events) != 2 {
		t.Fatalf("expected 2 events, got %d: %s", len(events), body)
	}
	if events[0].Status != "running" || events[1].Status != "completed" || events[1].PhasesRemaining != 0 {
		t.Fatalf("unexpected events: %+v", events)
	}

	pid1 := readPIDFile(t, pidPath)
	if err := syscall.Kill(pid1, 0); err != nil {
		t.Fatalf("deployed process %d not alive after HTTP 200: %v", pid1, err)
	}
	gotCwd, err := os.ReadFile(filepath.Join(cwdPath, "ran_in_cwd.txt"))
	if err != nil || string(gotCwd) != "ok" {
		t.Fatalf("cwd/args check failed: got=%q, err=%v", gotCwd, err)
	}

	// 2. Subsequent deployment runs stop command (killing pid1) and starts a new process.
	resp2 := postUpdateServer(t, ctx, srv.URL, "svc", helperBytes, sig)
	body2, _ := io.ReadAll(resp2.Body)
	resp2.Body.Close()
	if resp2.StatusCode != http.StatusOK {
		t.Fatalf("deploy 2 status = %d, body = %q", resp2.StatusCode, body2)
	}

	pid2 := readPIDFile(t, pidPath)
	if pid2 == pid1 {
		t.Fatalf("expected new pid, still %d", pid2)
	}
	if !waitForProcessExit(pid1, 2*time.Second) {
		t.Fatalf("old process %d still alive after replacement", pid1)
	}
	if err := syscall.Kill(pid2, 0); err != nil {
		t.Fatalf("new process %d not alive: %v", pid2, err)
	}

	// 3. Early crash before emitting .sock returns 500 with stderr.
	dep := deps["svc"]
	dep.StartCommand = "exec " + binPath + " crash-early " + pidPath
	deps["svc"] = dep
	resp3 := postUpdateServer(t, ctx, srv.URL, "svc", helperBytes, sig)
	body3, _ := io.ReadAll(resp3.Body)
	resp3.Body.Close()
	if resp3.StatusCode != http.StatusInternalServerError || !strings.Contains(string(body3), "boom before socket") {
		t.Fatalf("early crash status = %d, body = %q", resp3.StatusCode, body3)
	}

	// 4. Mid-stream phase failure emits {"error": ...} JSON line.
	dep.StartCommand = "exec " + binPath + " fail-phase " + pidPath
	deps["svc"] = dep
	resp4 := postUpdateServer(t, ctx, srv.URL, "svc", helperBytes, sig)
	body4, _ := io.ReadAll(resp4.Body)
	resp4.Body.Close()
	if resp4.StatusCode != http.StatusOK || !strings.Contains(string(body4), `"error"`) {
		t.Fatalf("mid-stream failure status = %d, body = %q", resp4.StatusCode, body4)
	}

	// 5. Stop command failure returns 500 before starting the new process.
	dep.StopCommand = "echo cannot-stop >&2; exit 1"
	dep.StartCommand = "echo should-not-run >&2; exit 9"
	deps["svc"] = dep
	resp5 := postUpdateServer(t, ctx, srv.URL, "svc", helperBytes, sig)
	body5, _ := io.ReadAll(resp5.Body)
	resp5.Body.Close()
	if resp5.StatusCode != http.StatusInternalServerError || !strings.Contains(string(body5), "cannot-stop") {
		t.Fatalf("stop failure status = %d, body = %q", resp5.StatusCode, body5)
	}
}

func buildTestServiceBinary(t *testing.T) []byte {
	t.Helper()
	dir := t.TempDir()
	src := filepath.Join(dir, "main.go")
	bin := filepath.Join(dir, "svc")

	code := `package main

import (
	"encoding/json"
	"fmt"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"
)

type phaseEvent struct {
	Plugin          string ` + "`json:\"plugin\"`" + `
	Phase           string ` + "`json:\"phase\"`" + `
	Stage           string ` + "`json:\"stage\"`" + `
	Status          string ` + "`json:\"status\"`" + `
	TotalPhases     int    ` + "`json:\"total_phases\"`" + `
	PhasesCompleted int    ` + "`json:\"phases_completed\"`" + `
	PhasesRemaining int    ` + "`json:\"phases_remaining\"`" + `
}

func main() {
	mode := "ok"
	if len(os.Args) > 1 {
		mode = os.Args[1]
	}
	if len(os.Args) > 2 {
		_ = os.WriteFile(os.Args[2], []byte(fmt.Sprintf("%d\n", os.Getpid())), 0o644)
	}
	if mode == "crash-early" {
		fmt.Fprintln(os.Stderr, "boom before socket")
		os.Exit(2)
	}
	_ = os.WriteFile("ran_in_cwd.txt", []byte(mode), 0o644)

	tmpDir, err := os.MkdirTemp("", "test-phase-stream-*")
	if err != nil {
		os.Exit(1)
	}
	defer os.RemoveAll(tmpDir)

	sockPath := filepath.Join(tmpDir, "socket.sock")
	ln, err := net.Listen("unix", sockPath)
	if err != nil {
		os.Exit(1)
	}
	defer ln.Close()

	fmt.Println("starting service...")
	fmt.Println(sockPath)

	conn, err := ln.Accept()
	if err != nil {
		os.Exit(1)
	}

	enc := json.NewEncoder(conn)
	_ = enc.Encode(phaseEvent{
		Plugin: "test.plugin", Phase: "test.plugin.run", Stage: "begin",
		Status: "running", TotalPhases: 1, PhasesCompleted: 0, PhasesRemaining: 1,
	})
	if mode == "fail-phase" {
		_ = enc.Encode(phaseEvent{
			Plugin: "test.plugin", Phase: "test.plugin.run", Stage: "begin",
			Status: "failed", TotalPhases: 1, PhasesCompleted: 0, PhasesRemaining: 1,
		})
		conn.Close()
		return
	}
	_ = enc.Encode(phaseEvent{
		Plugin: "test.plugin", Phase: "test.plugin.run", Stage: "begin",
		Status: "completed", TotalPhases: 1, PhasesCompleted: 1, PhasesRemaining: 0,
	})
	conn.Close()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGTERM, syscall.SIGINT)
	select {
	case <-sigCh:
	case <-time.After(30 * time.Second):
	}
}
`
	if err := os.WriteFile(src, []byte(code), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command("go", "build", "-o", bin, src).CombinedOutput()
	if err != nil {
		t.Fatalf("build test service binary: %v\n%s", err, out)
	}
	data, err := os.ReadFile(bin)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func parseNDJSONEvents(t *testing.T, data []byte) []core.PhaseEvent {
	t.Helper()
	var events []core.PhaseEvent
	scanner := bufio.NewScanner(bytes.NewReader(data))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		var ev core.PhaseEvent
		if err := json.Unmarshal([]byte(line), &ev); err != nil {
			t.Fatalf("unmarshal event %q: %v", line, err)
		}
		events = append(events, ev)
	}
	if err := scanner.Err(); err != nil {
		t.Fatal(err)
	}
	return events
}

func readPIDFile(t *testing.T, path string) int {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read pid file %s: %v", path, err)
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(data)))
	if err != nil || pid <= 0 {
		t.Fatalf("invalid pid in %s: %q", path, data)
	}
	return pid
}

func postRaw(handler http.Handler) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/update", bytes.NewReader(nil)))
	return rec
}

func postUpdateServer(t *testing.T, ctx context.Context, url, deploymentName string, binary, sig []byte) *http.Response {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	if deploymentName != "" {
		if err := writer.WriteField(fieldDeploymentName, deploymentName); err != nil {
			t.Fatal(err)
		}
	}
	if err := writeFile(writer, fieldBinary, "binary", binary); err != nil {
		t.Fatal(err)
	}
	if err := writeFile(writer, fieldSignature, "sig", sig); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, &body)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", writer.FormDataContentType())
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	return resp
}

func postUpdate(t *testing.T, handler http.Handler, deploymentName string, binary, sig []byte) *httptest.ResponseRecorder {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	if deploymentName != "" {
		if err := writer.WriteField(fieldDeploymentName, deploymentName); err != nil {
			t.Fatal(err)
		}
	}
	if err := writeFile(writer, fieldBinary, "binary", binary); err != nil {
		t.Fatal(err)
	}
	if err := writeFile(writer, fieldSignature, "sig", sig); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/update", &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}

func writeFile(w *multipart.Writer, field, filename string, data []byte) error {
	part, err := w.CreateFormFile(field, filename)
	if err != nil {
		return err
	}
	_, err = io.Copy(part, bytes.NewReader(data))
	return err
}

func captureLogs(t *testing.T) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	origOut := log.Writer()
	origFlags := log.Flags()
	log.SetOutput(&buf)
	t.Cleanup(func() {
		log.SetOutput(origOut)
		log.SetFlags(origFlags)
	})
	return &buf
}

func TestMultipartLimitsAtLeast256MiB(t *testing.T) {
	const minBytes = 256 << 20
	if maxBinaryBytes < minBytes {
		t.Fatalf("maxBinaryBytes = %d, want >= %d", maxBinaryBytes, minBytes)
	}
	if maxMultipartMemory != 0 {
		t.Fatalf("maxMultipartMemory = %d, want 0", maxMultipartMemory)
	}
	if maxMultipartBodyBytes <= maxBinaryBytes+ed25519SignatureLimit {
		t.Fatalf("maxMultipartBodyBytes = %d, want > %d", maxMultipartBodyBytes, maxBinaryBytes+ed25519SignatureLimit)
	}
}

func TestUpdateHandlerLogsErrorsAndWarnings(t *testing.T) {
	deps, priv1, _, _ := newTestDeployments(t)
	handler := updateHandler(deps)
	binary := []byte("new-app1-binary")
	sig := ed25519.Sign(priv1, binary)

	logs := captureLogs(t)

	// Invalid multipart form logs underlying error.
	postRaw(handler)
	if !strings.Contains(logs.String(), "parse multipart form") || !strings.Contains(logs.String(), "Content-Type isn't multipart/form-data") {
		t.Errorf("expected parse multipart form error in logs, got %q", logs.String())
	}

	// Missing deployment_name logs warning.
	logs.Reset()
	postUpdate(t, handler, "", binary, sig)
	if !strings.Contains(logs.String(), "warning: missing deployment_name") {
		t.Errorf("expected missing deployment_name warning in logs, got %q", logs.String())
	}

	// Unknown deployment logs warning.
	logs.Reset()
	postUpdate(t, handler, "missing-app", binary, sig)
	if !strings.Contains(logs.String(), `warning: deployment "missing-app" not found`) {
		t.Errorf("expected unknown deployment warning in logs, got %q", logs.String())
	}

	// Short signature logs warning with actual/expected length.
	logs.Reset()
	postUpdate(t, handler, "app1", binary, sig[:10])
	if !strings.Contains(logs.String(), "signature verification failed") || !strings.Contains(logs.String(), "got 10 bytes, want 64") {
		t.Errorf("expected signature length detail in logs, got %q", logs.String())
	}

	// Missing form file logs underlying error.
	logs.Reset()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	if err := writer.WriteField(fieldDeploymentName, "app1"); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/update", &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Errorf("missing binary status = %d, want 400", rec.Code)
	}
	if !strings.Contains(logs.String(), "missing form file binary") || !strings.Contains(logs.String(), "no such file") {
		t.Errorf("expected missing form file detail in logs, got %q", logs.String())
	}
}

func TestStartAndWatchCommandLogsStderr(t *testing.T) {
	dir := t.TempDir()
	logs := captureLogs(t)

	proc, err := startAndWatchCommand(DeploymentConfig{
		Cwd:          dir,
		StartCommand: "echo soft-warning >&2",
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := <-proc.waitCh; err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(logs.String(), "warning:") || !strings.Contains(logs.String(), "soft-warning") {
		t.Errorf("expected stderr warning in logs, got %q", logs.String())
	}

	logs.Reset()
	proc2, err := startAndWatchCommand(DeploymentConfig{
		Cwd:          dir,
		StartCommand: "echo hard-error >&2; exit 7",
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := <-proc2.waitCh; err == nil {
		t.Fatal("expected non-nil error")
	}
	if !strings.Contains(logs.String(), "error:") || !strings.Contains(logs.String(), "hard-error") {
		t.Errorf("expected stderr error in logs, got %q", logs.String())
	}
}

func TestStreamSocketStatusLogsInvalidJSONAndFailure(t *testing.T) {
	logs := captureLogs(t)
	serverConn, clientConn := net.Pipe()
	t.Cleanup(func() {
		serverConn.Close()
		clientConn.Close()
	})

	go func() {
		_, _ = io.WriteString(clientConn, "not-json\n")
		_, _ = io.WriteString(clientConn, `{"plugin":"p","phase":"ph","stage":"begin","status":"failed","total_phases":1,"phases_completed":0,"phases_remaining":1}`+"\n")
		clientConn.Close()
	}()

	rec := httptest.NewRecorder()
	waitCh := make(chan error)
	stderrBuf := &boundedBuffer{limit: maxStderrBytes}
	streamSocketStatus(context.Background(), rec, serverConn, waitCh, stderrBuf)

	if !strings.Contains(logs.String(), "warning: invalid phase event JSON") || !strings.Contains(logs.String(), "not-json") {
		t.Errorf("expected invalid JSON warning in logs, got %q", logs.String())
	}
	if !strings.Contains(logs.String(), `error: phase stream: phase "ph" (p) failed`) {
		t.Errorf("expected phase failure error in logs, got %q", logs.String())
	}
}

func assertNoMultipartTempFiles(t *testing.T, dir string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read temp dir %s: %v", dir, err)
	}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), "multipart-") {
			t.Fatalf("multipart temp file left behind: %s", entry.Name())
		}
	}
}

func TestUpdateHandlerDeletesMultipartTempFiles(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("TMPDIR", tmpDir)

	deps, priv1, _, _ := newTestDeployments(t)
	handler := updateHandler(deps)
	binary := []byte("new-app1-binary")
	sig := ed25519.Sign(priv1, binary)

	stubDeploy(t, func(_ context.Context, w http.ResponseWriter, _ DeploymentConfig) error {
		assertNoMultipartTempFiles(t, tmpDir)
		w.WriteHeader(http.StatusOK)
		return nil
	})

	rec := postUpdate(t, handler, "app1", binary, sig)
	if rec.Code != http.StatusOK {
		t.Fatalf("valid update status = %d, body = %q", rec.Code, rec.Body)
	}
	assertNoMultipartTempFiles(t, tmpDir)

	// A malformed query string makes ParseMultipartForm return an error after
	// populating r.MultipartForm with temp files on disk.
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	if err := writer.WriteField(fieldDeploymentName, "app1"); err != nil {
		t.Fatal(err)
	}
	if err := writeFile(writer, fieldBinary, "binary", binary); err != nil {
		t.Fatal(err)
	}
	if err := writeFile(writer, fieldSignature, "sig", sig); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/update?%zz", &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("bad query status = %d, want 400, body = %q", rec.Code, rec.Body)
	}
	assertNoMultipartTempFiles(t, tmpDir)
}
